export const stages = ["received", "out_for_delivery", "delivered"] as const;
export type Stage = (typeof stages)[number];
export type Tracking = {
  status: Stage;
  history: { eventId: string; status: Stage; occurredAt: string }[];
};
export const diagnostics = ["replay", "out-of-order", "invalid"] as const;
export type Action = "dispatch" | "deliver" | (typeof diagnostics)[number];
export type Result = {
  partition: number;
  offset: number;
  eventId?: string;
  outcome: "applied" | "duplicate" | "rejected" | "conflict" | "dead_lettered" | "pending";
};

export function nextAction(status?: Stage) {
  if (status === "received") return "dispatch";
  if (status === "out_for_delivery") return "deliver";
  return null;
}

export function timeline(createdAt: string, acceptedAt?: string, tracking?: Tracking) {
  return [
    { key: "created", time: createdAt },
    { key: "accepted", time: acceptedAt },
    ...stages.map((key) => ({
      key,
      time: tracking?.history.find((change) => change.status === key)?.occurredAt,
    })),
  ] as const;
}

export type Availability = "up" | "down" | "unknown";
export function probeStatus(value?: boolean): Availability {
  if (value === undefined) return "unknown";
  return value ? "up" : "down";
}
