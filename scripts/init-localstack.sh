#!/usr/bin/env bash
# Create the local SNS topic, SQS queues, DLQs, subscriptions, and DynamoDB table.
# Idempotent: safe to run more than once against the same LocalStack.
set -euo pipefail

export AWS_PAGER=""
export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-us-east-1}"
export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"

ENDPOINT="${AWS_ENDPOINT_URL:-http://localstack:4566}"

aws_cli() {
  aws --cli-connect-timeout 5 --cli-read-timeout 30 \
    --endpoint-url "$ENDPOINT" --region "$AWS_DEFAULT_REGION" "$@"
}

echo "waiting for LocalStack at ${ENDPOINT}"
ready=0
for _ in $(seq 1 60); do
  if aws_cli sns list-topics >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 2
done
if [[ "$ready" -ne 1 ]]; then
  echo "LocalStack did not become ready" >&2
  exit 1
fi

TOPIC_ARN="$(aws_cli sns create-topic --name order-created --query TopicArn --output text)"
attrs=$(mktemp)
trap 'rm -f "$attrs"' EXIT

subscribe_queue() {
  local name="$1" dlq_url dlq_arn queue_url queue_arn count
  dlq_url=$(aws_cli sqs create-queue --queue-name "${name}-dlq" --query QueueUrl --output text)
  dlq_arn=$(aws_cli sqs get-queue-attributes --queue-url "$dlq_url" --attribute-names QueueArn --query Attributes.QueueArn --output text)
  queue_url=$(aws_cli sqs create-queue --queue-name "$name" --query QueueUrl --output text)
  queue_arn=$(aws_cli sqs get-queue-attributes --queue-url "$queue_url" --attribute-names QueueArn --query Attributes.QueueArn --output text)

  cat >"$attrs" <<EOF
{
  "QueueUrl": "${queue_url}",
  "Attributes": {
    "VisibilityTimeout": "30",
    "RedrivePolicy": "{\"deadLetterTargetArn\":\"${dlq_arn}\",\"maxReceiveCount\":\"5\"}",
    "Policy": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Sid\":\"AllowSNS\",\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"sns.amazonaws.com\"},\"Action\":\"sqs:SendMessage\",\"Resource\":\"${queue_arn}\",\"Condition\":{\"ArnEquals\":{\"aws:SourceArn\":\"${TOPIC_ARN}\"}}}]}"
  }
}
EOF
  aws_cli sqs set-queue-attributes --cli-input-json "file://$attrs"
  count=$(aws_cli sns list-subscriptions-by-topic --topic-arn "$TOPIC_ARN" \
    --query "length(Subscriptions[?Endpoint=='${queue_arn}'])" --output text)
  if [[ "$count" == "0" || "$count" == "None" ]]; then
    aws_cli sns subscribe --topic-arn "$TOPIC_ARN" --protocol sqs \
      --notification-endpoint "$queue_arn" --attributes RawMessageDelivery=false >/dev/null
  fi
  echo "$name queue=$queue_url dlq=$dlq_url"
}

subscribe_queue order-created
subscribe_queue tracking-orders

if ! aws_cli dynamodb describe-table --table-name fulfillments >/dev/null 2>&1; then
  aws_cli dynamodb create-table \
    --table-name fulfillments \
    --attribute-definitions AttributeName=orderId,AttributeType=S \
    --key-schema AttributeName=orderId,KeyType=HASH \
    --billing-mode PAY_PER_REQUEST >/dev/null
fi
aws_cli dynamodb wait table-exists --table-name fulfillments

echo "topic_arn=${TOPIC_ARN}"
echo "dynamodb_table=fulfillments"
