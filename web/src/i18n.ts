export const languages = {
  "en-US": "English (US)",
  "pt-BR": "Português (Brasil)",
} as const;

export type Locale = keyof typeof languages;
const preferenceKey = "brewdrop.language";

export function resolveLocale(preferences: readonly string[], saved?: string | null): Locale {
  if (saved === "en-US" || saved === "pt-BR") return saved;
  for (const language of preferences) {
    const base = language.toLowerCase().split("-")[0];
    if (base === "pt") return "pt-BR";
    if (base === "en") return "en-US";
  }
  return "en-US";
}

export function initialLocale(): Locale {
  const preferences = navigator.languages?.length ? navigator.languages : [navigator.language];
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(preferenceKey);
  } catch {
    // Storage may be disabled by the browser.
  }
  return resolveLocale(preferences, saved);
}

export function rememberLocale(locale: Locale) {
  try {
    localStorage.setItem(preferenceKey, locale);
  } catch {
    // The selection still applies to the current page.
  }
}

export const menu = {
  ESP: "Espresso",
  LAT: "Latte",
  CLD: "Cold Brew",
  CHA: "Masala Chai",
  SPW: "Sparkling Water",
  OJ: "Orange Juice",
};

export type Sku = keyof typeof menu;

const english = {
  language: "Language",
  eyebrow: "Beverage delivery",
  intro: "Place an order. The counter saves it, publishes",
  outro: ", and the fulfillment desk marks it accepted.",
  name: "Name",
  address: "Address",
  drinks: "Drinks",
  drink: "Drink",
  quantity: "Quantity",
  remove: "Remove",
  add: "Add drink",
  notes: "Notes",
  sending: "Sending…",
  submit: "Place order",
  session: "This session",
  waiting: "Waiting",
  required: "Please fill in this field.",
  invalidQuantity: "Enter a whole number from 1 to 50.",
  invalidOrder: "Check your order details and try again.",
  unavailable: "Could not place the order. Please try again later.",
  newOrder: "New order",
  trackingTitle: "Delivery timeline",
  platform: "Services",
  up: "Online",
  down: "Offline",
  unknown: "Unknown",
  checking: "Checking",
  refresh: "Check services",
  observability: "Observability",
  created: "Order placed",
  accepted: "Accepted by fulfillment",
  received: "Received by tracking",
  out_for_delivery: "Out for delivery",
  delivered: "Delivered",
  dispatch: "Simulate dispatch",
  deliver: "Simulate delivery",
  replay: "Replay event",
  "out-of-order": "Out of order",
  invalid: "Invalid event",
  replayHint: "Send the last applied event again with the same ID.",
  earlyHint: "Try delivery before dispatch or return to the initial status.",
  dlqHint: "Publish a malformed record to test the dead-letter queue.",
  simulator: "Kafka tests",
  locked: "Available once tracking receives the order.",
  processing: "Waiting for the consumer…",
  applied: "Event applied",
  duplicate: "Duplicate ignored",
  rejected: "Transition rejected",
  dead_lettered: "Sent to the DLQ",
  conflict: "Event ID conflict",
  pending: "Published, processing unconfirmed",
  unconfirmed: "No confirmation. Check the services and timeline before retrying.",
  stale: "The order changed. Refreshing the timeline…",
  partition: "Partition",
  eventLog: "Recent tests",
  retrying: "Update failed. Retrying…",
  emptyHint: "Place an order to follow its journey and try the Kafka tests.",
  order: "Order",
  optional: "optional",
  tools: "Open in a new tab",
  event: "Event",
  empty: "No orders yet",
  complete: "Delivery complete",
  demoTitle: "Delivery simulator",
  nameExample: "Customer name",
  addressExample: "Street, number and city",
  notesExample: "e.g. No sugar",
  demoOff: "Accepted",
  menu,
};

export const messages: Record<Locale, typeof english> = {
  "en-US": english,
  "pt-BR": {
    language: "Idioma",
    eyebrow: "Entrega de bebidas",
    intro: "Ao receber seu pedido, o sistema registra os dados e publica o evento",
    outro: ". Em seguida, a equipe de expedição confirma o recebimento.",
    name: "Nome",
    address: "Endereço",
    drinks: "Bebidas",
    drink: "Bebida",
    quantity: "Quantidade",
    remove: "Remover",
    add: "Adicionar bebida",
    notes: "Observações",
    sending: "Enviando…",
    submit: "Fazer pedido",
    session: "Pedidos desta sessão",
    waiting: "Aguardando",
    required: "Preencha este campo.",
    invalidQuantity: "Informe um número inteiro de 1 a 50.",
    invalidOrder: "Confira os dados do pedido e tente novamente.",
    unavailable: "Não foi possível fazer o pedido. Tente novamente mais tarde.",
    newOrder: "Novo pedido",
    trackingTitle: "Acompanhamento",
    platform: "Serviços",
    up: "Online",
    down: "Indisponível",
    unknown: "Sem leitura",
    checking: "Verificando",
    refresh: "Verificar serviços",
    observability: "Observabilidade",
    created: "Pedido criado",
    accepted: "Aceito pela expedição",
    received: "Recebido pelo rastreamento",
    out_for_delivery: "Saiu para entrega",
    delivered: "Entregue",
    dispatch: "Simular saída para entrega",
    deliver: "Simular entrega",
    replay: "Reenviar evento",
    "out-of-order": "Fora de ordem",
    invalid: "Evento inválido",
    replayHint: "Reenvia o último evento aplicado com o mesmo ID.",
    earlyHint: "Tenta entregar antes da saída ou voltar ao estado inicial.",
    dlqHint: "Publica uma mensagem incompleta para testar a fila de mensagens inválidas.",
    simulator: "Testes do Kafka",
    locked: "Disponíveis quando o rastreamento receber o pedido.",
    processing: "Aguardando o consumidor…",
    applied: "Evento aplicado",
    duplicate: "Duplicata ignorada",
    rejected: "Transição rejeitada",
    dead_lettered: "Enviado à DLQ",
    conflict: "Conflito de ID",
    pending: "Publicado, sem confirmação do consumo",
    unconfirmed: "Sem confirmação. Confira os serviços e o histórico antes de tentar novamente.",
    stale: "O pedido mudou. Atualizando o histórico…",
    partition: "Partição",
    eventLog: "Testes recentes",
    retrying: "Falha na atualização. Tentando novamente…",
    emptyHint: "Faça um pedido para acompanhar a entrega e testar os eventos do Kafka.",
    order: "Pedido",
    optional: "opcional",
    tools: "Abrir em nova aba",
    event: "Evento",
    empty: "Nenhum pedido ainda",
    complete: "Entrega concluída",
    demoTitle: "Simulador de entregas",
    nameExample: "Nome do cliente",
    addressExample: "Rua, número e cidade",
    notesExample: "Ex. Sem açúcar",
    demoOff: "Aceito",
    menu: {
      ESP: "Café expresso",
      LAT: "Latte",
      CLD: "Cold brew",
      CHA: "Masala chai",
      SPW: "Água com gás",
      OJ: "Suco de laranja",
    },
  },
};
