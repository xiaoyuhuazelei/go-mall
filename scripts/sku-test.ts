/**
 * 多规格 SKU 端到端测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 准备：
 *   cd scripts
 *   npm install
 *
 * 运行：
 *   npx ts-node --transpile-only sku-test.ts
 *   npm run sku-test
 *
 * 参数：
 *   --base-url http://127.0.0.1:8080
 *   --password 123456
 *   --keep-data
 *   --mysql-container mall-mysql
 *   --mysql-user root / --mysql-password 123456 / --mysql-db mall
 *
 * 说明：脚本会注册测试管理员并用 docker exec 改库授予 role=1，
 *      再通过 docker exec 查询 SKU/商品聚合库存，验证事务链路。
 */

import * as http from "http";
import * as https from "https";
import { URL } from "url";
import { execFileSync } from "child_process";

interface ApiResult {
  status: number;
  body: any;
  raw: string;
  headers: Record<string, string | string[] | undefined>;
}

const argv = process.argv.slice(2);

function argValue(name: string, fallback: string): string {
  const index = argv.indexOf(`--${name}`);
  if (index !== -1 && argv[index + 1]) {
    return argv[index + 1];
  }
  const inline = argv.find((item) => item.startsWith(`--${name}=`));
  return inline ? inline.slice(name.length + 3) : fallback;
}

const BASE_URL = argValue("base-url", "http://127.0.0.1:8080").replace(/\/+$/, "");
const PASSWORD = argValue("password", "123456");
const KEEP_DATA = argv.includes("--keep-data");
const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

function mysqlExec(sql: string): void {
  execFileSync(
    "docker",
    ["exec", MYSQL_CONTAINER, "mysql", `-u${MYSQL_USER}`, `-p${MYSQL_PASSWORD}`, MYSQL_DB, "-e", sql],
    { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
  );
}

function grantAdmin(target: string): void {
  try {
    mysqlExec(`UPDATE users SET role = 1 WHERE username = '${target}'`);
  } catch (error: any) {
    const stderr = error && error.stderr ? String(error.stderr) : String(error);
    throw new Error(`授予管理员失败（docker exec ${MYSQL_CONTAINER} mysql ...）: ${stderr.trim()}`);
  }
}

function mysqlValue(sql: string): string {
  try {
    const out = execFileSync(
      "docker",
      ["exec", MYSQL_CONTAINER, "mysql", `-u${MYSQL_USER}`, `-p${MYSQL_PASSWORD}`, "-N", "-B", MYSQL_DB, "-e", sql],
      { encoding: "utf8" },
    );
    return String(out).trim();
  } catch (error: any) {
    const stderr = error && error.stderr ? String(error.stderr) : String(error);
    throw new Error(`查询数据库失败: ${stderr.trim()}`);
  }
}

function mysqlRow(sql: string): number[] {
  const raw = mysqlValue(sql);
  return raw === "" ? [] : raw.split(/\s+/).map((value) => Number(value));
}

function productStock(productId: number | undefined): number[] {
  if (!productId) return [];
  return mysqlRow(`SELECT stock, locked_stock, sales FROM products WHERE id = ${productId}`);
}

function skuStock(skuId: number | undefined): number[] {
  if (!skuId) return [];
  return mysqlRow(`SELECT stock, locked_stock, sales FROM product_skus WHERE id = ${skuId}`);
}

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const cyan = (text: string): string => paint(36, text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const yellow = (text: string): string => paint(33, text);

let checks = 0;
let failures = 0;

function step(title: string): void {
  console.log(`\n${cyan("==")} ${title}`);
}

function pass(text: string): void {
  console.log(`  ${green("PASS")}  ${text}`);
}

function fail(text: string, detail?: string): void {
  console.log(`  ${red("FAIL")}  ${text}`);
  if (detail) {
    console.log(`        ${gray(detail)}`);
  }
  failures += 1;
}

function check(condition: boolean, text: string, detail?: string): void {
  checks += 1;
  if (condition) {
    pass(text);
  } else {
    fail(text, detail);
  }
}

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : undefined;
}

function checkCode(result: ApiResult, status: number, code: number, text: string): void {
  checks += 1;
  const actualCode = result.body ? result.body.code : undefined;
  if (result.status === status && actualCode === code) {
    pass(`${text} [HTTP ${result.status} / code ${actualCode}]`);
    return;
  }
  fail(
    `${text} [期望 HTTP ${status} / code ${code}，实际 HTTP ${result.status} / code ${
      actualCode === undefined ? "-" : actualCode
    }]`,
    result.raw ? `响应: ${result.raw}` : undefined,
  );
}

function api(
  method: string,
  path: string,
  options: { body?: unknown; token?: string } = {},
): Promise<ApiResult> {
  return new Promise<ApiResult>((resolve) => {
    let url: URL;
    try {
      url = new URL(`${BASE_URL}${path}`);
    } catch (error) {
      resolve({ status: 0, body: null, raw: `非法 URL: ${String(error)}`, headers: {} });
      return;
    }

    const isTls = url.protocol === "https:";
    const transport = isTls ? https : http;
    const payload = options.body === undefined ? null : Buffer.from(JSON.stringify(options.body), "utf8");

    const headers: Record<string, string | number> = {};
    if (options.token) {
      headers.Authorization = `Bearer ${options.token}`;
    }
    if (payload) {
      headers["Content-Type"] = "application/json";
      headers["Content-Length"] = payload.length;
    }

    const request = transport.request(
      {
        protocol: url.protocol,
        hostname: url.hostname,
        port: url.port || (isTls ? 443 : 80),
        path: `${url.pathname}${url.search}`,
        method,
        headers,
        timeout: 15000,
      },
      (response) => {
        const chunks: Buffer[] = [];
        response.on("data", (chunk: Buffer) => chunks.push(chunk));
        response.on("end", () => {
          const raw = Buffer.concat(chunks).toString("utf8");
          let body: any = null;
          if (raw) {
            try {
              body = JSON.parse(raw);
            } catch {
              body = null;
            }
          }
          resolve({ status: response.statusCode || 0, body, raw, headers: response.headers });
        });
      },
    );

    request.on("timeout", () => request.destroy(new Error("请求超时（15s）")));
    request.on("error", (error: Error) => resolve({ status: 0, body: null, raw: String(error), headers: {} }));

    if (payload) {
      request.write(payload);
    }
    request.end();
  });
}

function findSku(product: any, code: string): any {
  const skus = product && Array.isArray(product.skus) ? product.skus : [];
  for (const sku of skus) {
    if (sku.sku_code === code) {
      return sku;
    }
  }
  return undefined;
}

async function main(): Promise<void> {
  const stamp = new Date()
    .toISOString()
    .replace(/[-:TZ.]/g, "")
    .slice(0, 14);
  const username = `sku${stamp}`;
  const categoryName = `CAT-SKU-${stamp}`;
  const productName = `PHONE-SKU-${stamp}`;
  const legacyName = `LEGACY-SKU-${stamp}`;

  let token: string | undefined;
  let categoryId: number | undefined;
  let productId: number | undefined;
  let legacyId: number | undefined;

  step(`0. 健康检查 ${BASE_URL}/healthz`);
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(yellow("服务不可用，请先启动后端并执行 db-init"));
    console.log(gray(`返回: ${health.raw}`));
    process.exit(2);
  }
  pass("服务已就绪");

  step(`1. 注册管理员账号 ${username}`);
  const register = await api("POST", "/api/v1/users", {
    body: { username, password: PASSWORD, nickname: "SKU-TEST" },
  });
  if (!(register.body && register.body.code === 20002)) {
    checkCode(register, 200, 0, "注册成功");
  }
  grantAdmin(username);

  const login = await api("POST", "/api/v1/auth/login", {
    body: { username, password: PASSWORD },
  });
  const loginData = dataOf(login);
  token = loginData ? loginData.token : undefined;
  check(Boolean(token), "管理员登录拿到 token");

  step("2. 创建分类");
  const category = await api("POST", "/api/v1/categories", {
    token,
    body: { name: categoryName, sort: 1 },
  });
  checkCode(category, 200, 0, "创建分类");
  categoryId = dataOf(category) ? dataOf(category).id : undefined;

  step("3. 旧接口兼容：旧 price/stock 自动生成默认 SKU");
  const legacy = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name: legacyName,
      description: "legacy product",
      price: "9.90",
      stock: 3,
    },
  });
  checkCode(legacy, 200, 0, "旧字段创建商品");
  const legacyData = dataOf(legacy);
  legacyId = legacyData ? legacyData.id : undefined;
  check(
    Boolean(legacyData) && Array.isArray(legacyData.skus) && legacyData.skus.length === 1,
    "自动生成一个 SKU",
  );
  const legacyDefault = findSku(legacyData, "DEFAULT");
  check(Boolean(legacyDefault) && legacyDefault.spec === "默认", "默认 SKU 编码/规格正确");
  check(Boolean(legacyDefault) && legacyDefault.is_default === true, "默认 SKU 标记正确");

  step("4. 创建多 SKU 商品");
  const product = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name: productName,
      description: "sku test product",
      skus: [
        {
          sku_code: "BLACK-M",
          spec: "颜色:黑;尺码:M",
          price: "19.90",
          stock: 5,
          status: 1,
          is_default: false,
        },
        {
          sku_code: "WHITE-L",
          spec: "颜色:白;尺码:L",
          price: "29.90",
          stock: 7,
          status: 1,
          is_default: true,
        },
      ],
    },
  });
  checkCode(product, 200, 0, "创建多 SKU 商品");
  const productData = dataOf(product);
  productId = productData ? productData.id : undefined;
  const skuA = findSku(productData, "BLACK-M");
  const skuB = findSku(productData, "WHITE-L");
  check(
    Boolean(productData) && Array.isArray(productData.skus) && productData.skus.length === 2,
    "返回两个 SKU",
  );
  check(Boolean(productData) && productData.price === "19.90", "商品聚合价为最低 SKU 价");
  check(Boolean(productData) && productData.stock === 12, "商品聚合库存为 SKU 之和");
  check(Boolean(skuB) && productData.default_sku_id === skuB.id, "默认 SKU 为 WHITE-L");

  step("5. SKU 入参校验");
  const duplicateCode = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name: `${productName}-DUPCODE`,
      skus: [
        { sku_code: "SAME", spec: "颜色:黑", price: "1.00", stock: 1, status: 1 },
        { sku_code: "SAME", spec: "颜色:白", price: "2.00", stock: 1, status: 1 },
      ],
    },
  });
  checkCode(duplicateCode, 409, 30011, "同一商品 SKU 编码重复被拒绝");

  const duplicateSpec = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name: `${productName}-DUPSPEC`,
      skus: [
        { sku_code: "S1", spec: "相同规格", price: "1.00", stock: 1, status: 1 },
        { sku_code: "S2", spec: "相同规格", price: "2.00", stock: 1, status: 1 },
      ],
    },
  });
  checkCode(duplicateSpec, 409, 30012, "同一商品 SKU 规格重复被拒绝");

  const allDisabled = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name: `${productName}-DISABLED`,
      skus: [{ sku_code: "S1", spec: "停用", price: "1.00", stock: 1, status: 0, is_default: false }],
    },
  });
  checkCode(allDisabled, 400, 10001, "至少保留一个启用 SKU");

  step("6. 上架与公开详情");
  const publish = await api("PATCH", `/api/v1/products/${productId}/status`, {
    token,
    body: { status: 1 },
  });
  checkCode(publish, 200, 0, "上架商品");

  const detail = await api("GET", `/api/v1/products/${productId}`);
  const detailData = dataOf(detail);
  check(
    Boolean(detailData) && Array.isArray(detailData.skus) && detailData.skus.length === 2,
    "公开详情返回两个启用 SKU",
  );
  const detailSkuA = findSku(detailData, "BLACK-M");
  check(Boolean(detailSkuA) && detailSkuA.price === "19.90", "SKU 价格正确");

  step("7. 购物车按 SKU 加购与旧 product_id 兼容");
  const badSku = await api("POST", "/api/v1/cart/items", {
    token,
    body: { sku_id: 999999999, quantity: 1 },
  });
  checkCode(badSku, 404, 30009, "不存在的 SKU 被拒绝");

  const addByProduct = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: productId, quantity: 1 },
  });
  checkCode(addByProduct, 200, 0, "旧 product_id 加购");
  const addByProductData = dataOf(addByProduct);
  check(Boolean(addByProductData) && addByProductData.sku_id === skuB.id, "旧 product_id 落到默认 SKU");
  check(Boolean(addByProductData) && addByProductData.sku_code === "WHITE-L", "购物车返回 SKU 编码");

  const addBySku = await api("POST", "/api/v1/cart/items", {
    token,
    body: { sku_id: skuA.id, quantity: 2 },
  });
  checkCode(addBySku, 200, 0, "按 sku_id 加购");
  const addBySkuData = dataOf(addBySku);
  check(Boolean(addBySkuData) && addBySkuData.sku_id === skuA.id, "购物车使用指定 SKU");

  step("8. 下单：按 SKU 扣减并维护聚合库存");
  const order = await api("POST", "/api/v1/orders", {
    token,
    body: {
      cart_item_ids: [addByProductData.id, addBySkuData.id],
      receiver_name: "张三",
      receiver_phone: "13800138000",
      receiver_address: "北京市朝阳区某某路 1 号",
    },
  });
  checkCode(order, 200, 0, "创建订单");
  const orderData = dataOf(order);
  const orderId = orderData ? orderData.id : undefined;
  check(Boolean(orderData) && orderData.total_amount === "69.70", "订单总额按 SKU 价格计算");
  check(
    Boolean(orderData) && Array.isArray(orderData.items) && orderData.items.length === 2,
    "订单明细包含两个 SKU",
  );
  const orderItemA = orderData ? orderData.items.find((item: any) => item.sku_id === skuA.id) : undefined;
  check(Boolean(orderItemA) && orderItemA.sku_code === "BLACK-M", "订单明细保存 SKU 编码快照");
  check(Boolean(orderItemA) && orderItemA.sku_spec === "颜色:黑;尺码:M", "订单明细保存 SKU 规格快照");

  let row = skuStock(skuA.id);
  check(row[0] === 3 && row[1] === 2 && row[2] === 0, "SKU A 库存/锁定正确");
  row = skuStock(skuB.id);
  check(row[0] === 6 && row[1] === 1 && row[2] === 0, "SKU B 库存/锁定正确");
  row = productStock(productId);
  check(row[0] === 9 && row[1] === 3 && row[2] === 0, "商品聚合库存/锁定正确");

  step("9. 取消订单释放 SKU 库存");
  const cancel = await api("POST", `/api/v1/orders/${orderId}/cancel`, { token });
  checkCode(cancel, 200, 0, "取消订单");
  row = skuStock(skuA.id);
  check(row[0] === 5 && row[1] === 0, "SKU A 库存释放");
  row = skuStock(skuB.id);
  check(row[0] === 7 && row[1] === 0, "SKU B 库存释放");
  row = productStock(productId);
  check(row[0] === 12 && row[1] === 0, "商品聚合库存释放");

  step("10. 支付确认销量");
  const addForPay = await api("POST", "/api/v1/cart/items", {
    token,
    body: { sku_id: skuA.id, quantity: 1 },
  });
  const addForPayData = dataOf(addForPay);
  const payOrder = await api("POST", "/api/v1/orders", {
    token,
    body: {
      cart_item_ids: [addForPayData.id],
      receiver_name: "张三",
      receiver_phone: "13800138000",
      receiver_address: "北京市朝阳区某某路 1 号",
    },
  });
  const payOrderData = dataOf(payOrder);
  const payOrderId = payOrderData ? payOrderData.id : undefined;
  const pay = await api("POST", `/api/v1/orders/${payOrderId}/pay`, { token });
  checkCode(pay, 200, 0, "支付订单");
  row = skuStock(skuA.id);
  check(row[0] === 4 && row[1] === 0 && row[2] === 1, "SKU A 销量 +1，锁定清零");
  row = productStock(productId);
  check(row[0] === 11 && row[1] === 0 && row[2] === 1, "商品聚合销量 +1，锁定清零");

  step("11. 多 SKU 商品拒绝旧 price 更新");
  const legacyUpdate = await api("PUT", `/api/v1/products/${productId}`, {
    token,
    body: { price: "1.00" },
  });
  checkCode(legacyUpdate, 400, 10001, "多 SKU 商品必须通过 skus 更新");

  step("12. 停用 SKU 与公开/管理端可见性");
  const updateSkus = await api("PUT", `/api/v1/products/${productId}`, {
    token,
    body: {
      skus: [
        {
          id: skuA.id,
          sku_code: "BLACK-M",
          spec: "颜色:黑;尺码:M",
          price: "19.90",
          stock: 4,
          status: 0,
          is_default: false,
        },
        {
          id: skuB.id,
          sku_code: "WHITE-L",
          spec: "颜色:白;尺码:L",
          price: "29.90",
          stock: 7,
          status: 1,
          is_default: true,
        },
      ],
    },
  });
  checkCode(updateSkus, 200, 0, "停用 SKU A");

  const detailAfter = await api("GET", `/api/v1/products/${productId}`);
  const detailAfterData = dataOf(detailAfter);
  check(
    Boolean(detailAfterData) && Array.isArray(detailAfterData.skus) && detailAfterData.skus.length === 1,
    "公开详情只返回启用 SKU",
  );
  check(findSku(detailAfterData, "WHITE-L") !== undefined, "公开详情保留 SKU B");
  check(Boolean(detailAfterData) && detailAfterData.price === "29.90", "聚合价按启用 SKU 重算");
  check(Boolean(detailAfterData) && detailAfterData.stock === 7, "聚合库存按启用 SKU 重算");

  const adminList = await api(
    "GET",
    `/api/v1/admin/products?keyword=${encodeURIComponent(productName)}`,
    { token },
  );
  const adminListData = dataOf(adminList);
  const adminProduct = adminListData && adminListData.list ? adminListData.list[0] : undefined;
  check(Boolean(findSku(adminProduct, "BLACK-M")), "管理端列表返回停用 SKU");

  const addDisabled = await api("POST", "/api/v1/cart/items", {
    token,
    body: { sku_id: skuA.id, quantity: 1 },
  });
  checkCode(addDisabled, 400, 30010, "停用 SKU 无法加购");

  step("13. 清理测试数据");
  if (KEEP_DATA) {
    console.log(gray(`--keep-data 已指定，跳过清理。分类 ID=${categoryId} 商品 ID=${productId} 旧商品 ID=${legacyId}`));
  } else {
    await api("DELETE", "/api/v1/cart", { token });
    const deleteProduct = await api("DELETE", `/api/v1/products/${productId}`, { token });
    checkCode(deleteProduct, 200, 0, "删除多 SKU 商品");
    const deleteLegacy = await api("DELETE", `/api/v1/products/${legacyId}`, { token });
    checkCode(deleteLegacy, 200, 0, "删除旧接口商品");
    const deleteCategory = await api("DELETE", `/api/v1/categories/${categoryId}`, { token });
    checkCode(deleteCategory, 200, 0, "删除分类");
  }

  console.log("");
  if (failures === 0) {
    console.log(green(`全部通过：${checks} 项检查`));
    process.exit(0);
  }
  console.log(red(`失败 ${failures} 项 / 共 ${checks} 项检查`));
  process.exit(1);
}

main().catch((error: unknown) => {
  console.error(red(`脚本异常: ${String(error)}`));
  process.exit(1);
});
