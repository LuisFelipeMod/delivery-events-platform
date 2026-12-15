import { useEffect, useState, type FormEvent } from "react";
import { createOrder, demoEnabled, InvalidOrderError } from "./api";
import {
  initialLocale,
  languages,
  menu,
  messages,
  rememberLocale,
  type Locale,
  type Sku,
} from "./i18n";

import { Orders, Services, Tools, type PlacedOrder } from "./Delivery";
import { Icon } from "./Icons";

const skus = Object.keys(menu) as Sku[];
const locales = Object.keys(languages) as Locale[];
type Line = { key: string; sku: Sku; quantity: number };

export function App() {
  const [locale, setLocale] = useState(initialLocale);
  const t = messages[locale];
  const [customerName, setCustomerName] = useState("");
  const [address, setAddress] = useState("");
  const [notes, setNotes] = useState("");
  const [lines, setLines] = useState<Line[]>([{ key: "line-1", sku: "ESP", quantity: 1 }]);
  const [orders, setOrders] = useState<PlacedOrder[]>([]);
  const [error, setError] = useState<"invalidOrder" | "unavailable" | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    const items = lines.map(({ sku, quantity }) => ({ sku, name: menu[sku], quantity }));
    setSubmitting(true);
    try {
      const created = await createOrder(
        {
          customerName: customerName.trim(),
          address: address.trim(),
          items,
          notes: notes.trim() ? notes.trim() : null,
        },
        crypto.randomUUID(),
      );
      setOrders((current) => [
        {
          id: created.id,
          customerName: created.customerName,
          items,
          createdAt: created.createdAt,
        },
        ...current,
      ]);
      setNotes("");
    } catch (caught) {
      setError(caught instanceof InvalidOrderError ? "invalidOrder" : "unavailable");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main>
      <header>
        <div className="masthead">
          <div className="brand">
            <span className="mark">
              <Icon name="cup" size={31} />
            </span>
            <h1>Brewdrop</h1>
            <p className="eyebrow">{demoEnabled ? t.demoTitle : t.eyebrow}</p>
          </div>
          <div className="language-switch" role="group" aria-label={t.language}>
            {locales.map((language) => (
              <button
                key={language}
                type="button"
                lang={language}
                title={languages[language]}
                aria-label={`${language} · ${languages[language]}`}
                aria-pressed={locale === language}
                onClick={() => {
                  setLocale(language);
                  rememberLocale(language);
                }}
              >
                {language}
              </button>
            ))}
          </div>
        </div>
        {!demoEnabled && (
          <p className="lede">
            {t.intro} <code>order.created</code>
            {t.outro}
          </p>
        )}
      </header>
      {demoEnabled && <Services locale={locale} />}
      <div className="layout">
        <div className="sidebar">
          <form
            className="panel"
            onSubmit={onSubmit}
            onInvalid={(event) => {
              const field = event.target;
              if (field instanceof HTMLInputElement) {
                field.setCustomValidity(field.type === "number" ? t.invalidQuantity : t.required);
              }
            }}
            onInput={(event) => {
              if (event.target instanceof HTMLInputElement) event.target.setCustomValidity("");
            }}
          >
            <h2>
              <Icon name="cup" size={22} />
              {t.newOrder}
            </h2>
            <label>
              {t.name}
              <input
                placeholder={t.nameExample}
                value={customerName}
                onChange={(event) => setCustomerName(event.target.value)}
                required
                maxLength={80}
                autoComplete="name"
              />
            </label>
            <label>
              {t.address}
              <input
                placeholder={t.addressExample}
                value={address}
                onChange={(event) => setAddress(event.target.value)}
                required
                maxLength={200}
                autoComplete="street-address"
              />
            </label>
            <fieldset>
              <legend>{t.drinks}</legend>
              {lines.map((line) => (
                <div className="line" key={line.key}>
                  <select
                    aria-label={t.drink}
                    value={line.sku}
                    onChange={(event) =>
                      setLines((current) =>
                        current.map((item) =>
                          item.key === line.key
                            ? { ...item, sku: event.target.value as Sku }
                            : item,
                        ),
                      )
                    }
                  >
                    {skus.map((sku) => (
                      <option key={sku} value={sku}>
                        {t.menu[sku]}
                      </option>
                    ))}
                  </select>
                  <input
                    aria-label={t.quantity}
                    type="number"
                    min={1}
                    max={50}
                    value={line.quantity}
                    onChange={(event) => {
                      const quantity = Number(event.target.value);
                      setLines((current) =>
                        current.map((item) =>
                          item.key === line.key
                            ? {
                                ...item,
                                quantity:
                                  Number.isInteger(quantity) && quantity >= 1 ? quantity : 1,
                              }
                            : item,
                        ),
                      );
                    }}
                  />
                  {lines.length > 1 ? (
                    <button
                      type="button"
                      className="icon-button"
                      title={t.remove}
                      aria-label={t.remove}
                      onClick={() =>
                        setLines((current) => current.filter((item) => item.key !== line.key))
                      }
                    >
                      <Icon name="close" />
                    </button>
                  ) : null}
                </div>
              ))}
              <button
                type="button"
                className="text"
                onClick={() =>
                  setLines((current) => [
                    ...current,
                    { key: crypto.randomUUID(), sku: "LAT", quantity: 1 },
                  ])
                }
              >
                <Icon name="plus" size={16} />
                {t.add}
              </button>
            </fieldset>
            <label>
              <span>
                {t.notes} <small>({t.optional})</small>
              </span>
              <input
                placeholder={t.notesExample}
                value={notes}
                onChange={(event) => setNotes(event.target.value)}
                maxLength={280}
              />
            </label>
            {error ? (
              <p role="alert" className="error">
                {t[error]}
              </p>
            ) : null}
            <button className="primary" type="submit" disabled={submitting}>
              {submitting ? t.sending : t.submit} <Icon name="arrow" />
            </button>
          </form>
          {demoEnabled && <Tools locale={locale} />}
        </div>
        <Orders orders={orders} locale={locale} />
      </div>
    </main>
  );
}
