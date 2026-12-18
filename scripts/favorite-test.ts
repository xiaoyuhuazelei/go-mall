/**
 * 用户收藏测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 覆盖收藏主链路：
 *   1. 未登录访问收藏接口 → 401 / 10003
 *   2. 商品 ID 参数校验 → 400 / 10001；收藏不存在商品 → 404 / 30005
 *   3. 收藏、重复收藏幂等、收藏状态和收藏列表
 *   4. 列表按收藏时间倒序、分页、商品卡片字段（含已下架商品）
 *   5. 并发重复收藏只落一行，唯一键兜底
 *   6. 不同用户收藏互相隔离，越权取消不影响对方
 *   7. 取消收藏幂等，取消后可重新收藏且生成新的记录
 *   8. 商品软删除后从收藏列表消失；再次收藏/查询状态返回 404，取消孤儿记录成功
 *
 * 运行（需服务已启动、MySQL/Redis 容器在跑）：
 *   cd scripts
 *   npx ts-node --transpile-only favorite-test.ts
 */

import * as http from "http";
import * as https from "https";
import { URL } from "url";
import { execFileSync } from "child_process";

interface ApiResult {
  status: number;
  body: any;
  raw: string;
}

interface UserSession {
  token: string;
  userId: number;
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
const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const cyan = (text: string): string => paint(36, text);

let checks = 0;
let failures = 0;

function check(ok: boolean, name: string, detail = ""): void {
  checks += 1;
  if (ok) {
    console.log(`  ${green("PASS")}  ${name}`);
    return;
  }
  failures += 1;
  console.log(`  ${red("FAIL")}  ${name}${detail ? `\n        ${detail}` : ""}`);
}

function api(
  method: string,
  path: string,
  options: { token?: string; body?: any } = {},
): Promise<ApiResult> {
  const url = new URL(BASE_URL + path);
  const payload = options.body === undefined ? undefined : JSON.stringify(options.body);
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }

  return new Promise((resolve, reject) => {
    const client = url.protocol === "https:" ? https : http;
    const req = client.request(
      {
        method,
        hostname: url.hostname,
        port: url.port,
        path: url.pathname + url.search,
        headers,
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on("data", (chunk: Buffer) => chunks.push(chunk));
        res.on("end", () => {
          const raw = Buffer.concat(chunks).toString("utf8");
          let body: any = null;
          try {
            body = raw ? JSON.parse(raw) : null;
          } catch {
            body = null;
          }
          resolve({ status: res.statusCode || 0, body, raw });
        });
      },
    );
    req.on("error", reject);
    if (payload !== undefined) {
      req.write(payload);
    }
    req.end();
  });
}

function checkCode(result: ApiResult, status: number, code: number, label: string): void {
  const ok = result.status === status && Boolean(result.body && result.body.code === code);
  check(ok, label, `want ${status}/${code}, got ${result.status}/${result.body ? result.body.code : "-"}: ${result.raw}`);
}

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : null;
}

function mustData(result: ApiResult, action: string): any {
  const data = dataOf(result);
  if (data === null) {
    throw new Error(`${action}失败: ${result.raw}`);
  }
  return data;
}

function mysqlScalar(sql: string): string {
  const out = execFileSync(
    "docker",
    [
      "exec",
      MYSQL_CONTAINER,
      "mysql",
      "-N",
      "-B",
      `-u${MYSQL_USER}`,
      `-p${MYSQL_PASSWORD}`,
      MYSQL_DB,
      "-e",
      sql,
    ],
    { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
  );
  return String(out).trim();
}

function grantAdmin(target: string): void {
  const sql = `UPDATE users SET role = 1 WHERE username = '${target}'`;
  try {
    mysqlScalar(sql);
  } catch (error: any) {
    const stderr = error && error.stderr ? String(error.stderr) : String(error);
    throw new Error(`授予管理员失败（docker exec ${MYSQL_CONTAINER} mysql ...）: ${stderr.trim()}`);
  }
}

async function registerAndLogin(username: string, nickname: string): Promise<UserSession> {
  const register = await api("POST", "/api/v1/users", {
    body: { username, password: PASSWORD, nickname },
  });
  if (register.status !== 200 && !(register.body && register.body.code === 20002)) {
    throw new Error(`注册失败(${username}): ${register.raw}`);
  }
  const login = await api("POST", "/api/v1/auth/login", {
    body: { username, password: PASSWORD },
  });
  const data = dataOf(login);
  if (!data || !data.token || !data.user || !data.user.id) {
    throw new Error(`登录失败(${username}): ${login.raw}`);
  }
  return { token: data.token as string, userId: Number(data.user.id) };
}

async function createProduct(
  token: string,
  categoryId: number,
  name: string,
  price: string,
  stock: number,
): Promise<any> {
  const result = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name,
      description: "favorite test",
      price,
      stock,
    },
  });
  return mustData(result, "创建测试商品");
}

async function main(): Promise<void> {
  const suffix = `${Date.now() % 1000000}`;
  const stamp = new Date().toISOString().replace(/[-:TZ.]/g, "").slice(0, 14);
  const adminName = `favadmin${suffix}`;
  const buyer1Name = `favbuyer1${suffix}`;
  const buyer2Name = `favbuyer2${suffix}`;

  console.log(cyan("用户收藏测试"));

  // ---------------------------------------------------------------- 准备数据
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(red("服务不可用，请先启动服务"));
    process.exit(2);
  }

  const admin = await registerAndLogin(adminName, "FAV-ADMIN");
  grantAdmin(adminName);
  const buyer1 = await registerAndLogin(buyer1Name, "FAV-BUYER1");
  const buyer2 = await registerAndLogin(buyer2Name, "FAV-BUYER2");

  const category = await api("POST", "/api/v1/categories", {
    token: admin.token,
    body: { name: `FAV-CAT-${stamp}`, sort: 1 },
  });
  const categoryData = mustData(category, "创建分类");
  const categoryId = Number(categoryData.id);
  const categoryName = String(categoryData.name);

  const p1Name = `FAV-P1-${stamp}`;
  const p2Name = `FAV-P2-${stamp}`;
  const p3Name = `FAV-P3-${stamp}`;
  const p4Name = `FAV-P4-${stamp}`;
  const p1 = await createProduct(admin.token, categoryId, p1Name, "9.90", 10);
  const p2 = await createProduct(admin.token, categoryId, p2Name, "19.90", 5);
  const p3 = await createProduct(admin.token, categoryId, p3Name, "29.90", 3);
  const p4 = await createProduct(admin.token, categoryId, p4Name, "39.90", 2);

  // p2 上架，其余商品保持默认下架，用于验证收藏列表保留已下架商品。
  const p2Shelf = await api("PATCH", `/api/v1/products/${p2.id}/status`, {
    token: admin.token,
    body: { status: 1 },
  });
  checkCode(p2Shelf, 200, 0, "测试商品 p2 上架成功");

  const missingProductId = Number(
    mysqlScalar("SELECT COALESCE(MAX(id), 0) + 1000 FROM products"),
  );

  // ---------------------------------------------------------------- 1. 鉴权
  const authCases: Array<{ method: string; path: string; label: string; body?: any }> = [
    { method: "GET", path: "/api/v1/favorites", label: "未登录查询收藏列表被拒（401 / 10003）" },
    {
      method: "POST",
      path: "/api/v1/favorites",
      label: "未登录收藏商品被拒（401 / 10003）",
      body: { product_id: p1.id },
    },
    {
      method: "GET",
      path: `/api/v1/favorites/${p1.id}/status`,
      label: "未登录查询收藏状态被拒（401 / 10003）",
    },
    {
      method: "DELETE",
      path: `/api/v1/favorites/${p1.id}`,
      label: "未登录取消收藏被拒（401 / 10003）",
    },
  ];
  for (const item of authCases) {
    const result = await api(item.method, item.path, { body: item.body });
    checkCode(result, 401, 10003, item.label);
  }

  // ---------------------------------------------------------------- 2. 参数与不存在的商品
  checkCode(
    await api("POST", "/api/v1/favorites", { token: buyer1.token, body: {} }),
    400,
    10001,
    "缺少 product_id 被拒（400 / 10001）",
  );
  checkCode(
    await api("POST", "/api/v1/favorites", {
      token: buyer1.token,
      body: { product_id: 0 },
    }),
    400,
    10001,
    "product_id=0 被拒（400 / 10001）",
  );
  checkCode(
    await api("GET", "/api/v1/favorites/0/status", { token: buyer1.token }),
    400,
    10001,
    "状态查询的 product_id=0 被拒（400 / 10001）",
  );
  checkCode(
    await api("DELETE", "/api/v1/favorites/0", { token: buyer1.token }),
    400,
    10001,
    "取消收藏的 product_id=0 被拒（400 / 10001）",
  );
  checkCode(
    await api("POST", "/api/v1/favorites", {
      token: buyer1.token,
      body: { product_id: missingProductId },
    }),
    404,
    30005,
    "收藏不存在的商品返回 404 / 30005",
  );
  checkCode(
    await api("GET", `/api/v1/favorites/${missingProductId}/status`, {
      token: buyer1.token,
    }),
    404,
    30005,
    "不存在商品的状态查询返回 404 / 30005",
  );
  const missingRemove = await api("DELETE", `/api/v1/favorites/${missingProductId}`, {
    token: buyer1.token,
  });
  check(
    missingRemove.status === 200 &&
      missingRemove.body &&
      missingRemove.body.code === 0 &&
      missingRemove.body.data &&
      missingRemove.body.data.favorited === false,
    "取消不存在的收藏幂等成功并返回 favorited=false",
    missingRemove.raw,
  );

  // ---------------------------------------------------------------- 3. 收藏、重复收藏与列表
  const initialStatus = await api("GET", `/api/v1/favorites/${p1.id}/status`, {
    token: buyer1.token,
  });
  const initialStatusData = mustData(initialStatus, "查询初始收藏状态");
  check(
    initialStatus.status === 200 &&
      initialStatusData.product_id === p1.id &&
      initialStatusData.favorited === false,
    "初始收藏状态为 false",
    initialStatus.raw,
  );

  const add1 = await api("POST", "/api/v1/favorites", {
    token: buyer1.token,
    body: { product_id: p1.id },
  });
  const add1Data = mustData(add1, "收藏商品 p1");
  check(
    add1.status === 200 &&
      add1Data.product_id === p1.id &&
      add1Data.favorited === true,
    "收藏商品 p1 成功",
    add1.raw,
  );

  const add1Again = await api("POST", "/api/v1/favorites", {
    token: buyer1.token,
    body: { product_id: p1.id },
  });
  const add1AgainData = mustData(add1Again, "重复收藏商品 p1");
  check(
    add1Again.status === 200 &&
      add1AgainData.product_id === p1.id &&
      add1AgainData.favorited === true,
    "重复收藏同一商品幂等成功",
    add1Again.raw,
  );
  check(
    mysqlScalar(
      `SELECT COUNT(*) FROM user_favorites WHERE user_id = ${buyer1.userId} AND product_id = ${p1.id}`,
    ) === "1",
    "重复收藏后数据库只有一行",
  );

  const p1Status = await api("GET", `/api/v1/favorites/${p1.id}/status`, {
    token: buyer1.token,
  });
  const p1StatusData = mustData(p1Status, "查询 p1 收藏状态");
  check(p1StatusData.favorited === true, "收藏后状态为 true", p1Status.raw);

  const list1 = await api("GET", "/api/v1/favorites", { token: buyer1.token });
  const list1Data = mustData(list1, "查询收藏列表");
  const p1Favorite = list1Data.list && list1Data.list[0];
  check(
    list1.status === 200 &&
      list1Data.total === 1 &&
      list1Data.page === 1 &&
      list1Data.size === 10 &&
      list1Data.list.length === 1 &&
      p1Favorite &&
      p1Favorite.product_id === p1.id,
    "收藏列表返回总数、分页信息和收藏项",
    list1.raw,
  );
  check(
    p1Favorite &&
      p1Favorite.product &&
      p1Favorite.product.id === p1.id &&
      p1Favorite.product.name === p1Name &&
      p1Favorite.product.price === "9.90" &&
      p1Favorite.product.stock === 10 &&
      p1Favorite.product.status === 0 &&
      p1Favorite.product.category_name === categoryName,
    "收藏列表复用商品卡片字段并保留已下架商品",
    list1.raw,
  );

  const add2 = await api("POST", "/api/v1/favorites", {
    token: buyer1.token,
    body: { product_id: p2.id },
  });
  checkCode(add2, 200, 0, "收藏上架商品 p2 成功");

  const listAll = await api("GET", "/api/v1/favorites", { token: buyer1.token });
  const listAllData = mustData(listAll, "查询买家 1 全部收藏");
  check(
    listAllData.total === 2 &&
      listAllData.list.length === 2 &&
      listAllData.list[0].product_id === p2.id &&
      listAllData.list[1].product_id === p1.id,
    "收藏列表按收藏时间倒序",
    listAll.raw,
  );

  const pageTwo = await api("GET", "/api/v1/favorites?page=2&size=1", {
    token: buyer1.token,
  });
  const pageTwoData = mustData(pageTwo, "查询收藏列表第二页");
  check(
    pageTwo.status === 200 &&
      pageTwoData.page === 2 &&
      pageTwoData.size === 1 &&
      pageTwoData.total === 2 &&
      pageTwoData.list.length === 1 &&
      pageTwoData.list[0].product_id === p1.id,
    "收藏列表分页正确",
    pageTwo.raw,
  );

  // ---------------------------------------------------------------- 4. 并发与用户隔离
  const concurrentResults = await Promise.all(
    Array.from({ length: 8 }, () =>
      api("POST", "/api/v1/favorites", {
        token: buyer2.token,
        body: { product_id: p3.id },
      }),
    ),
  );
  check(
    concurrentResults.every(
      (result) =>
        result.status === 200 &&
        result.body &&
        result.body.code === 0 &&
        result.body.data &&
        result.body.data.favorited === true,
    ),
    "并发重复收藏全部返回成功",
    concurrentResults.map((result) => result.raw).join(" | "),
  );
  check(
    mysqlScalar(
      `SELECT COUNT(*) FROM user_favorites WHERE user_id = ${buyer2.userId} AND product_id = ${p3.id}`,
    ) === "1",
    "并发重复收藏在数据库只落一行",
  );

  const buyer1List = await api("GET", "/api/v1/favorites", { token: buyer1.token });
  const buyer1ListData = mustData(buyer1List, "查询买家 1 收藏隔离");
  check(
    buyer1ListData.total === 2 &&
      buyer1ListData.list.every((item: any) => item.product_id !== p3.id),
    "买家 1 的收藏列表不包含买家 2 的收藏",
    buyer1List.raw,
  );

  const buyer2List = await api("GET", "/api/v1/favorites", { token: buyer2.token });
  const buyer2ListData = mustData(buyer2List, "查询买家 2 收藏隔离");
  check(
    buyer2ListData.total === 1 &&
      buyer2ListData.list[0].product_id === p3.id,
    "买家 2 只能看到自己的收藏",
    buyer2List.raw,
  );

  // 买家 2 取消买家 1 的 p2：接口按 user_id 删除，返回成功但不应动到买家 1。
  const crossRemove = await api("DELETE", `/api/v1/favorites/${p2.id}`, {
    token: buyer2.token,
  });
  checkCode(crossRemove, 200, 0, "跨用户取消收藏不报错（按当前用户幂等处理）");
  const p2Still = await api("GET", `/api/v1/favorites/${p2.id}/status`, {
    token: buyer1.token,
  });
  check(
    Boolean(p2Still.body && p2Still.body.data && p2Still.body.data.favorited === true),
    "买家 2 的取消请求不影响买家 1 的收藏",
    p2Still.raw,
  );

  const crossRemove2 = await api("DELETE", `/api/v1/favorites/${p3.id}`, {
    token: buyer1.token,
  });
  checkCode(crossRemove2, 200, 0, "买家 1 取消买家 2 的收藏不报错");
  const p3Still = await api("GET", `/api/v1/favorites/${p3.id}/status`, {
    token: buyer2.token,
  });
  check(
    Boolean(p3Still.body && p3Still.body.data && p3Still.body.data.favorited === true),
    "买家 1 的取消请求不影响买家 2 的收藏",
    p3Still.raw,
  );

  // ---------------------------------------------------------------- 5. 取消、重新收藏与页码清理
  const oldFavoriteId = p1Favorite ? Number(p1Favorite.id) : 0;
  const remove1 = await api("DELETE", `/api/v1/favorites/${p1.id}`, {
    token: buyer1.token,
  });
  const remove1Data = mustData(remove1, "取消收藏 p1");
  check(
    remove1.status === 200 &&
      remove1Data.product_id === p1.id &&
      remove1Data.favorited === false,
    "取消收藏 p1 成功",
    remove1.raw,
  );

  const p1AfterRemove = await api("GET", `/api/v1/favorites/${p1.id}/status`, {
    token: buyer1.token,
  });
  check(
    Boolean(
      p1AfterRemove.body && p1AfterRemove.body.data && p1AfterRemove.body.data.favorited === false,
    ),
    "取消收藏后状态为 false",
    p1AfterRemove.raw,
  );

  const removeAgain = await api("DELETE", `/api/v1/favorites/${p1.id}`, {
    token: buyer1.token,
  });
  checkCode(removeAgain, 200, 0, "重复取消收藏幂等成功");

  const reAdd1 = await api("POST", "/api/v1/favorites", {
    token: buyer1.token,
    body: { product_id: p1.id },
  });
  checkCode(reAdd1, 200, 0, "取消后可重新收藏 p1");
  const listAfterReAdd = await api("GET", "/api/v1/favorites", { token: buyer1.token });
  const listAfterReAddData = mustData(listAfterReAdd, "查询重新收藏后的列表");
  const p1NewFavorite = listAfterReAddData.list.find(
    (item: any) => item.product_id === p1.id,
  );
  check(
    Boolean(p1NewFavorite) && Number(p1NewFavorite.id) > oldFavoriteId,
    "重新收藏生成新的收藏记录",
    listAfterReAdd.raw,
  );

  checkCode(
    await api("POST", "/api/v1/favorites", {
      token: buyer1.token,
      body: { product_id: p4.id },
    }),
    200,
    0,
    "收藏 p4 用于软删除测试",
  );

  // ---------------------------------------------------------------- 6. 软删除商品
  const deleteP4 = await api("DELETE", `/api/v1/products/${p4.id}`, {
    token: admin.token,
  });
  checkCode(deleteP4, 200, 0, "软删除商品 p4 成功");

  const listAfterDelete = await api("GET", "/api/v1/favorites", { token: buyer1.token });
  const listAfterDeleteData = mustData(listAfterDelete, "查询软删除后的收藏列表");
  check(
    listAfterDeleteData.total === 2 &&
      listAfterDeleteData.list.every((item: any) => item.product_id !== p4.id),
    "软删除商品从收藏列表消失且总数同步减少",
    listAfterDelete.raw,
  );
  checkCode(
    await api("GET", `/api/v1/favorites/${p4.id}/status`, { token: buyer1.token }),
    404,
    30005,
    "软删除商品的收藏状态查询返回 404 / 30005",
  );
  checkCode(
    await api("POST", "/api/v1/favorites", {
      token: buyer1.token,
      body: { product_id: p4.id },
    }),
    404,
    30005,
    "再次收藏软删除商品返回 404 / 30005",
  );
  const removeOrphan = await api("DELETE", `/api/v1/favorites/${p4.id}`, {
    token: buyer1.token,
  });
  check(
    removeOrphan.status === 200 &&
      removeOrphan.body &&
      removeOrphan.body.code === 0 &&
      removeOrphan.body.data &&
      removeOrphan.body.data.favorited === false,
    "取消软删除商品的孤儿收藏记录成功",
    removeOrphan.raw,
  );

  // ---------------------------------------------------------------- 清理
  await api("DELETE", `/api/v1/favorites/${p1.id}`, { token: buyer1.token });
  await api("DELETE", `/api/v1/favorites/${p2.id}`, { token: buyer1.token });
  await api("DELETE", `/api/v1/favorites/${p3.id}`, { token: buyer2.token });
  await api("DELETE", `/api/v1/products/${p1.id}`, { token: admin.token });
  await api("DELETE", `/api/v1/products/${p2.id}`, { token: admin.token });
  await api("DELETE", `/api/v1/products/${p3.id}`, { token: admin.token });
  await api("DELETE", `/api/v1/categories/${categoryId}`, { token: admin.token });

  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项`);
  if (failures > 0) {
    console.log(gray("提示：收藏幂等、分页、软删除边界或错误码变化时，请同步更新本脚本与文档"));
  }
  process.exit(failures === 0 ? 0 : 1);
}

main().catch((error) => {
  console.log(red(`用户收藏测试异常: ${String(error)}`));
  process.exit(2);
});
