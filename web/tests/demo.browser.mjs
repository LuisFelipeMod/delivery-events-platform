// Run manually against an isolated local stack. This creates an order and one DLQ record.
import assert from "node:assert/strict";
import { chromium } from "playwright-core";

const base = new URL(process.env.WEB_URL ?? "http://localhost:8080");
assert.ok(["localhost", "127.0.0.1", "[::1]"].includes(base.hostname));
const browser = await chromium.launch({ channel: "chrome", chromiumSandbox: true });
try {
  const page = await browser.newPage({ locale: "pt-BR", viewport: { width: 1280, height: 900 } });
  const errors = [];
  page.on("pageerror", (err) => errors.push(err.message));
  page.setDefaultTimeout(15000);
  await page.goto(base.href);
  const button = (name) => page.getByRole("button", { name, exact: true });
  const screenshot = async (name) => {
    if (process.env.DEMO_SCREENSHOTS)
      await page.screenshot({
        path: process.env.DEMO_SCREENSHOTS + "/" + name + ".png",
        fullPage: true,
      });
  };
  await page.locator(".service .up").nth(4).waitFor();
  await screenshot("empty");
  assert.ok(await button("Reenviar evento").isDisabled());
  await page.getByLabel("Nome", { exact: true }).fill("Ana Costa");
  await page.getByLabel("Endereço", { exact: true }).fill("Rua do Café, 42");
  await page.getByLabel("Bebida", { exact: true }).selectOption("OJ");
  await button("Fazer pedido").click();
  await button("Simular saída para entrega").waitFor({ timeout: 60000 });
  await page.locator(".timeline .done").nth(2).waitFor({ timeout: 60000 });
  const id = await page.locator(".order-id").textContent();
  const history = async () => {
    const res = await page.request.get(new URL("/tracking-api/tracking/" + id, base).href);
    assert.equal(res.status(), 200);
    return (await res.json()).history;
  };
  const initial = await history();
  assert.equal(initial.length, 1);
  await screenshot("received");
  async function exercise(label, outcome) {
    await button(label).click();
    const newest = page.locator(".feedback li").first();
    await newest.locator("." + outcome).waitFor();
    assert.match(await newest.innerText(), /Offset \d+/);
    console.log(label, outcome);
  }
  await exercise("Reenviar evento", "duplicate");
  assert.match(
    await page.locator(".feedback li").first().innerText(),
    new RegExp(initial[0].eventId),
  );
  await exercise("Fora de ordem", "rejected");
  await exercise("Evento inválido", "dead_lettered");
  assert.deepEqual(await history(), initial);
  await exercise("Simular saída para entrega", "applied");
  await button("Simular entrega").waitFor();
  await page.locator("button[lang=en-US]").press("Enter");
  await page.getByText("1 × Orange Juice").waitFor();
  await exercise("Simulate delivery", "applied");
  await page.locator(".badge.delivered").waitFor();
  assert.equal(await page.locator(".timeline .done").count(), 5);
  assert.deepEqual(
    (await history()).map((item) => item.status),
    ["received", "out_for_delivery", "delivered"],
  );
  assert.equal(await page.locator(".advance").count(), 0);
  await screenshot("delivered");
  await page.locator("button[lang=pt-BR]").click();
  await page.getByText("1 × Suco de laranja").waitFor();
  for (const width of [820, 390, 320]) {
    await page.setViewportSize({ width, height: 820 });
    assert.ok(
      await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      "overflow at " + width,
    );
    if (width === 390) await screenshot("mobile");
  }
  assert.deepEqual(errors, []);
  console.log("Delivery confirmed", id);
} finally {
  await browser.close();
}
