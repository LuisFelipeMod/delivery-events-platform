import { useCallback, useEffect, useState } from "react";
import { demoEnabled, getHealth, getFulfillment, getTracking, simulate } from "./api";
import { diagnostics, nextAction, timeline, type Action, type Result } from "./demo";
import { messages, type Locale, type Sku } from "./i18n";
import { Icon, EmptyRoute } from "./Icons";

export type PlacedOrder = {
  id: string;
  customerName: string;
  createdAt: string;
  items: { sku: Sku; quantity: number }[];
};

function usePoll<T>(
  read: () => Promise<T>,
  interval: number,
  done?: (value: T) => boolean,
  enabled = true,
) {
  const [data, setData] = useState<T>();
  const [failed, setFailed] = useState(false);
  const [version, bump] = useState(0);
  useEffect(() => {
    if (!enabled) return;
    let stopped = false;
    let timer: number;
    async function update() {
      try {
        const latest = await read();
        if (stopped) return;
        setData(latest);
        setFailed(false);
        if (done?.(latest)) return;
      } catch {
        if (!stopped) setFailed(true);
      }
      if (!stopped) timer = window.setTimeout(update, interval);
    }
    void update();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [read, interval, enabled, version, done]);
  return { data, failed, refresh: () => bump((n) => n + 1) };
}

export function Services({ locale }: { locale: Locale }) {
  const t = messages[locale];
  const health = usePoll(getHealth, 10000);
  const services = {
    orders: "Orders",
    fulfillment: "Fulfillment",
    tracking: "Tracking",
    kafka: "Kafka",
    postgres: "PostgreSQL",
  };
  return (
    <section className="services" aria-label={t.platform}>
      <h2>
        <Icon name="activity" />
        {t.platform}
      </h2>
      {(Object.keys(services) as (keyof typeof services)[]).map((key) => {
        const state = health.data?.[key] ?? "checking";
        return (
          <div key={key} className="service">
            {services[key]}
            <span className={state}>
              <i />
              {t[state]}
            </span>
          </div>
        );
      })}
      <button
        className="icon-button"
        type="button"
        title={t.refresh}
        aria-label={t.refresh}
        onClick={health.refresh}
      >
        <Icon name="refresh" />
      </button>
    </section>
  );
}

export function Tools({ locale }: { locale: Locale }) {
  const t = messages[locale];
  return (
    <section className="tools">
      <h2>
        <Icon name="chart" />
        {t.observability}
      </h2>
      <div>
        {Object.entries({
          Grafana: "3000/d/brew-tracking",
          Jaeger: "16686/search?service=tracking-service",
          Prometheus: "9090",
        }).map(([name, target]) => (
          <a
            href={"http://localhost:" + target}
            key={name}
            target="_blank"
            rel="noopener noreferrer"
            title={t.tools}
          >
            {name}
            <Icon name="external" size={15} />
          </a>
        ))}
      </div>
    </section>
  );
}

type Entry = { action: Action; result?: Result; error?: "stale" | "unconfirmed" };
const testIcons = ["refresh", "swap", "alert"] as const;

function TestButtons({
  locale,
  locked,
  run,
}: {
  locale: Locale;
  locked: boolean;
  run?: (action: Action) => void;
}) {
  const t = messages[locale];
  const hints = [t.replayHint, t.earlyHint, t.dlqHint];
  return (
    <div className="tests">
      <h3>
        <Icon name="flask" size={17} />
        {t.simulator}
      </h3>
      <div className="test-actions">
        {diagnostics.map((action, i) => (
          <button
            type="button"
            key={action}
            title={hints[i]}
            disabled={locked || !run}
            onClick={() => run?.(action)}
          >
            <Icon name={testIcons[i]} size={16} />
            {t[action]}
          </button>
        ))}
      </div>
      {!run && <p className="hint">{t.locked}</p>}
    </div>
  );
}

const isAccepted = (s: Awaited<ReturnType<typeof getFulfillment>>) => s?.status === "accepted";
const isDelivered = (s: Awaited<ReturnType<typeof getTracking>>) => s?.status === "delivered";

function OrderCard({ order, locale }: { order: PlacedOrder; locale: Locale }) {
  const t = messages[locale];
  const [busy, setBusy] = useState<Action | null>(null);
  const [log, setLog] = useState<Entry[]>([]);
  const fulfillment = usePoll(
    useCallback(() => getFulfillment(order.id), [order.id]),
    2000,
    isAccepted,
  );
  const acceptedAt =
    fulfillment.data?.status === "accepted" ? fulfillment.data.acceptedAt : undefined;
  const tracking = usePoll(
    useCallback(() => getTracking(order.id), [order.id]),
    2000,
    isDelivered,
    demoEnabled,
  );
  const snapshot = tracking.data ?? undefined;
  const next = nextAction(snapshot?.status);
  const status = demoEnabled ? (snapshot?.status ?? "waiting") : acceptedAt ? "demoOff" : "waiting";
  const format = new Intl.DateTimeFormat(locale, {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
  async function run(action: Action) {
    if (busy) return;
    setBusy(action);
    let entry: Entry;
    try {
      const result = await simulate(order.id, action);
      entry = { action, result };
    } catch (err) {
      entry = {
        action,
        error: err instanceof Error && err.message === "stale" ? "stale" : "unconfirmed",
      };
    }
    setLog((entries) => [entry, ...entries].slice(0, 5));
    tracking.refresh();
    setBusy(null);
  }

  return (
    <article className="order">
      <div className="order-head">
        <div>
          <strong>{order.customerName}</strong>
          <p>{order.items.map(({ sku, quantity }) => quantity + " × " + t.menu[sku]).join(", ")}</p>
        </div>
        <span className={"badge " + status} role="status">
          {t[status]}
        </span>
      </div>
      <code className="order-id">{order.id}</code>
      {demoEnabled && (
        <>
          <ol className="timeline" aria-label={t.trackingTitle}>
            {timeline(order.createdAt, acceptedAt, snapshot).map(({ key, time }) => (
              <li key={key} className={time ? "done" : ""}>
                <i>{time && <Icon name="check" size={12} />}</i>
                <span>{t[key]}</span>
                {time ? (
                  <time dateTime={time} title={time}>
                    {format.format(new Date(time))}
                  </time>
                ) : (
                  <small>{t.waiting}</small>
                )}
              </li>
            ))}
          </ol>
          {next && (
            <button
              type="button"
              className="primary advance"
              disabled={!!busy || tracking.failed}
              onClick={() => run(next)}
            >
              <Icon name={next === "dispatch" ? "truck" : "check"} />
              {t[next]}
            </button>
          )}
          <TestButtons
            locale={locale}
            locked={!!busy || tracking.failed}
            run={snapshot ? run : undefined}
          />
          <div role="status" className="feedback">
            {busy && <p>{t.processing}</p>}
            {log.length > 0 && (
              <ul aria-label={t.eventLog}>
                {log.map(({ action, result, error }, i) => (
                  <li key={i}>
                    <strong>{t[action]}</strong>
                    {result && (
                      <>
                        <span className={result.outcome}>{t[result.outcome]}</span>
                        <small>
                          {t.partition} {result.partition} · Offset {result.offset}
                        </small>
                        {result.eventId && (
                          <code>
                            {t.event} · {result.eventId}
                          </code>
                        )}
                      </>
                    )}
                    {error && <span className="error">{t[error]}</span>}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </>
      )}
      {fulfillment.failed && (
        <p role="alert" className="error">
          Fulfillment · {t.retrying}
        </p>
      )}
      {tracking.failed && (
        <p role="alert" className="error">
          Tracking · {t.retrying}
        </p>
      )}
    </article>
  );
}

export function Orders({ locale, orders }: { locale: Locale; orders: PlacedOrder[] }) {
  const t = messages[locale];
  return (
    <section className="orders panel">
      <h2>
        <Icon name="route" size={22} />
        {t.session}
        <span className="count">{orders.length}</span>
      </h2>
      {orders.length === 0 ? (
        <>
          <div className="empty">
            <EmptyRoute />
            <strong>{t.empty}</strong>
            {demoEnabled && <p>{t.emptyHint}</p>}
          </div>
          {demoEnabled && <TestButtons locale={locale} locked />}
        </>
      ) : (
        orders.map((order) => <OrderCard key={order.id} order={order} locale={locale} />)
      )}
    </section>
  );
}
