import { probeStatus, type Action, type Result, type Tracking } from "./demo";

export const demoEnabled =
  (import.meta.env.VITE_DEMO_ENABLED ?? String(import.meta.env.DEV)) === "true";

export type OrderItem = {
  sku: string;
  name: string;
  quantity: number;
};

export type PublicOrder = {
  id: string;
  customerName: string;
  address: string;
  items: OrderItem[];
  notes: string | null;
  createdAt: string;
};

export type FulfillmentStatus = {
  orderId: string;
  eventId: string;
  status: string;
  customerName: string;
  itemCount: number;
  acceptedAt: string;
};

const ordersBase = import.meta.env.VITE_ORDERS_API_URL ?? "/orders-api";
const fulfillmentBase = import.meta.env.VITE_FULFILLMENT_API_URL ?? "/fulfillment-api";

export class InvalidOrderError extends Error {}

export async function createOrder(
  input: {
    customerName: string;
    address: string;
    items: OrderItem[];
    notes: string | null;
  },
  idempotencyKey: string,
): Promise<PublicOrder> {
  const response = await fetch(`${ordersBase}/orders`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      "idempotency-key": idempotencyKey,
    },
    body: JSON.stringify(input),
  });
  if (response.status === 400) {
    throw new InvalidOrderError();
  }
  if (!response.ok) {
    throw new Error(await errorMessage(response));
  }
  return response.json() as Promise<PublicOrder>;
}

export async function getFulfillment(orderId: string): Promise<FulfillmentStatus | null> {
  const response = await fetch(`${fulfillmentBase}/fulfillments/${orderId}`, {
    signal: AbortSignal.timeout(5000),
    cache: "no-store",
  });
  if (response.status === 404) {
    return null;
  }
  if (!response.ok) {
    throw new Error(await errorMessage(response));
  }
  return response.json() as Promise<FulfillmentStatus>;
}

async function errorMessage(response: Response): Promise<string> {
  try {
    const body = (await response.json()) as { message?: string; error?: string };
    return body.message ?? body.error ?? `request failed (${response.status})`;
  } catch {
    return `request failed (${response.status})`;
  }
}

export async function getTracking(id: string): Promise<Tracking | null> {
  const response = await fetch(`/tracking-api/tracking/${encodeURIComponent(id)}`, {
    signal: AbortSignal.timeout(5000),
    cache: "no-store",
  });
  if (response.status === 404) return null;
  if (!response.ok) throw new Error("tracking unavailable");
  return response.json();
}

export async function simulate(id: string, action: Action): Promise<Result> {
  const response = await fetch(`/demo/orders/${encodeURIComponent(id)}/${action}`, {
    method: "POST",
    headers: { "X-Brewdrop-Demo": "1" },
    signal: AbortSignal.timeout(16000),
  });
  if (!response.ok) throw new Error(response.status === 409 ? "stale" : "unconfirmed");
  return response.json();
}

async function checkAPI(base: string) {
  try {
    const res = await fetch(base + "/health", {
      signal: AbortSignal.timeout(3500),
      cache: "no-store",
    });
    return probeStatus(res.ok && (await res.json()).status === "ok");
  } catch {
    return probeStatus(false);
  }
}

async function probes(): Promise<{ kafka?: boolean; postgres?: boolean }> {
  try {
    const res = await fetch("/demo/health", {
      signal: AbortSignal.timeout(3500),
      cache: "no-store",
    });
    if (res.ok) return await res.json();
  } catch {
    // A failed simulator request says nothing about the two dependencies.
  }
  return {};
}

export async function getHealth() {
  const [orders, fulfillment, tracking, infra] = await Promise.all([
    checkAPI(ordersBase),
    checkAPI(fulfillmentBase),
    checkAPI("/tracking-api"),
    probes(),
  ]);
  return {
    orders,
    fulfillment,
    tracking,
    kafka: probeStatus(infra.kafka),
    postgres: probeStatus(infra.postgres),
  };
}
