/**
 * 清库脚本：MySQL + Redis + RocketMQ 一起清干净。
 *
 * 默认只打印「将要做什么」，必须显式加 --yes 才执行——这是不可撤销操作。
 *
 * 用法（在项目根目录或 scripts 目录都行）：
 *   cd scripts
 *   npx ts-node --transpile-only reset.ts                 # 只看计划，不执行
 *   npx ts-node --transpile-only reset.ts --yes           # 真正清库
 *   npm run reset -- --yes
 *
 * 常用参数：
 *   --yes                 确认执行（不加则只打印计划）
 *   --keep-users          保留用户表（只清商品/购物车/订单）
 *   --flush-redis         直接 FLUSHDB（默认只删 mall:* 前缀的 key）
 *   --skip-mysql          跳过 MySQL
 *   --skip-redis          跳过 Redis
 *   --skip-mq             跳过 RocketMQ
 *   --mysql-container     默认 mall-mysql
 *   --redis-container     默认 mall-redis
 *   --broker-container    默认 mall-rocketmq-broker
 *   --namesrv             默认 namesrv:9876（broker 容器内的地址）
 *   --cluster             默认 DefaultCluster
 *   --topic               默认 mall_order_timeout
 *   --group               默认 mall-order-timeout
 *   --key-prefix          默认 mall
 *
 * 说明：已投递但未到期的延迟消息（SCHEDULE_TOPIC_XXXX）无法通过删 topic 清掉，
 * 它们到点后仍会进入业务 topic；此时对应订单已不存在，消费者会直接确认忽略。
 */

import { execFileSync } from "child_process";

interface ApiResult {
  ok: boolean;
  out: string;
  err: string;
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

function has(name: string): boolean {
  return argv.includes(`--${name}`);
}

const CONFIRM = has("yes");
const KEEP_USERS = has("keep-users");
const FLUSH_REDIS = has("flush-redis");
const SKIP_MYSQL = has("skip-mysql");
const SKIP_REDIS = has("skip-redis");
const SKIP_MQ = has("skip-mq");

const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

const REDIS_CONTAINER = argValue("redis-container", "mall-redis");
const KEY_PREFIX = argValue("key-prefix", "mall");

const BROKER_CONTAINER = argValue("broker-container", "mall-rocketmq-broker");
const NAMESRV = argValue("namesrv", "namesrv:9876");
const CLUSTER = argValue("cluster", "DefaultCluster");
const TOPIC = argValue("topic", "mall_order_timeout");
const GROUP = argValue("group", "mall-order-timeout");

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const cyan = (text: string): string => paint(36, text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const yellow = (text: string): string => paint(33, text);

function step(title: string): void {
  console.log(`\n${cyan("==")} ${title}`);
}

function run(command: string, args: string[]): ApiResult {
  try {
    const out = execFileSync(command, args, { encoding: "utf8" });
    return { ok: true, out: out.trim(), err: "" };
  } catch (error) {
    const e = error as { stdout?: Buffer | string; stderr?: Buffer | string; message?: string };
    const stdout = e.stdout ? String(e.stdout).trim() : "";
    const stderr = e.stderr ? String(e.stderr).trim() : "";
    // mqadmin 很多错误打在 stdout 上，两个都要留，否则只剩一句 "Command failed"
    const detail = [stderr, stdout].filter((item) => item.length > 0).join("\n");
    return { ok: false, out: stdout, err: detail || String(e.message || error) };
  }
}

function docker(args: string[]): ApiResult {
  return run("docker", args);
}

/** mqadmin 可能在 PATH，也可能只在安装目录里；哪个能成功用哪个。 */
function mqadmin(args: string[]): ApiResult {
  const bins = ["mqadmin", "/home/rocketmq/rocketmq-4.9.7/bin/mqadmin"];
  let last: ApiResult = { ok: false, out: "", err: "未执行" };
  for (const bin of bins) {
    const result = docker(["exec", BROKER_CONTAINER, bin, ...args]);
    if (result.ok) {
      return result;
    }
    last = result;
    // 只有「可执行文件不存在」才换下一个路径；能拿到输出说明 mqadmin 真的跑了
    if (!/executable file not found|No such file or directory|not found in \$PATH/i.test(result.err)) {
      return result;
    }
  }
  return last;
}

function listTables(): string[] {
  const sql = `SELECT table_name FROM information_schema.tables WHERE table_schema='${MYSQL_DB}'`;
  const result = docker([
    "exec", MYSQL_CONTAINER,
    "mysql", "-N", "-B", `-u${MYSQL_USER}`, `-p${MYSQL_PASSWORD}`, "-e", sql,
  ]);
  if (!result.ok) {
    throw new Error(`读取表列表失败: ${result.err}`);
  }
  return result.out
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

// 先删子表再删主表；FOREIGN_KEY_CHECKS=0 只是兜底，顺序本身已经是对的
const DB_ORDER = [
  "order_items",
  "orders",
  "cart_items",
  "user_coupons",
  "coupons",
  "user_addresses",
  "user_favorites",
  "product_skus",
  "products",
  "categories",
  "users",
];

// truncateMysql 清空业务表，返回实际清理的表数量。
function truncateMysql(): number {
  step("1/3 MySQL");
  try {
    const existing = new Set(listTables());
    const targets = DB_ORDER.filter((table) => existing.has(table) && (table !== "users" || !KEEP_USERS));
    const skipped = DB_ORDER.filter((table) => existing.has(table) && table === "users" && KEEP_USERS);

    if (targets.length === 0) {
      console.log(yellow("  没有可清理的表（是否还没执行 db-init？）"));
      return 0;
    }

    const statements = ["SET FOREIGN_KEY_CHECKS=0", ...targets.map((table) => `TRUNCATE TABLE \`${table}\``), "SET FOREIGN_KEY_CHECKS=1"];
    const result = docker([
      "exec", MYSQL_CONTAINER,
      "mysql", "--default-character-set=utf8mb4", `-u${MYSQL_USER}`, `-p${MYSQL_PASSWORD}`, MYSQL_DB,
      "-e", `${statements.join("; ")};`,
    ]);
    if (!result.ok) {
      console.log(red(`  清理失败: ${brief(result.err)}`));
      return 0;
    }

    console.log(green(`  已 TRUNCATE: ${targets.join(", ")}`));
    if (skipped.length > 0) {
      console.log(gray(`  保留: ${skipped.join(", ")}`));
    }
    return targets.length;
  } catch (error) {
    console.log(red(`  ${String(error)}`));
    return 0;
  }
}

const REDIS_SCAN_SCRIPT = `
local cursor = "0"
local removed = 0
repeat
  local res = redis.call("SCAN", cursor, "MATCH", ARGV[1], "COUNT", 500)
  cursor = res[1]
  for _, key in ipairs(res[2]) do
    redis.call("UNLINK", key)
    removed = removed + 1
  end
until cursor == "0"
return removed
`.trim();

function main(): void {
  console.log(cyan("清库脚本（MySQL + Redis + RocketMQ）"));
  console.log(gray(`  数据库:   ${MYSQL_CONTAINER} / ${MYSQL_DB}`));
  console.log(gray(`  Redis:    ${REDIS_CONTAINER} / ${FLUSH_REDIS ? "FLUSHDB" : `${KEY_PREFIX}:*`}`));
  console.log(gray(`  RocketMQ: ${BROKER_CONTAINER} / ${TOPIC} @ ${NAMESRV}`));
  if (KEEP_USERS) {
    console.log(yellow("  注意:     --keep-users，用户表不会被清理"));
  }

  if (!CONFIRM) {
    console.log(`\n${yellow("未加 --yes，仅打印计划，未执行任何操作。")}`);
    console.log("确认要清空后重新执行：");
    console.log(gray("  npx ts-node --transpile-only reset.ts --yes"));
    process.exit(1);
  }

  // ---------------------------------------------------------- MySQL
  let truncated = 0;
  if (SKIP_MYSQL) {
    console.log(`\n${cyan("==")} 1/3 MySQL\n  ${gray("已跳过（--skip-mysql）")}`);
  } else {
    truncated = truncateMysql();
  }

  // ---------------------------------------------------------- Redis
  let redisDeleted = -1;
  if (SKIP_REDIS) {
    console.log(`\n${cyan("==")} 2/3 Redis\n  ${gray("已跳过（--skip-redis）")}`);
  } else {
    step("2/3 Redis");
    const args = FLUSH_REDIS
      ? ["exec", REDIS_CONTAINER, "redis-cli", "FLUSHDB"]
      : ["exec", REDIS_CONTAINER, "redis-cli", "EVAL", REDIS_SCAN_SCRIPT, "0", `${KEY_PREFIX}:*`];
    const result = docker(args);
    if (!result.ok) {
      console.log(red(`  清理失败: ${result.err}`));
    } else {
      const matched = result.out.match(/-?\d+/);
      redisDeleted = matched ? Number(matched[0]) : -1;
      console.log(green(FLUSH_REDIS ? "  已 FLUSHDB" : `  已删除 ${redisDeleted} 个 ${KEY_PREFIX}:* key`));
    }
  }

  // ---------------------------------------------------------- RocketMQ
  let mqOk = 0;
  let mqFailCount = 0;
  if (SKIP_MQ) {
    console.log(`\n${cyan("==")} 3/3 RocketMQ\n  ${gray("已跳过（--skip-mq）")}`);
  } else {
    step("3/3 RocketMQ");
    const tasks: Array<{ label: string; args: string[] }> = [
      { label: `删除 topic ${TOPIC}`, args: ["deleteTopic", "-n", NAMESRV, "-c", CLUSTER, "-t", TOPIC] },
      { label: `删除重试 topic %RETRY%${GROUP}`, args: ["deleteTopic", "-n", NAMESRV, "-c", CLUSTER, "-t", `%RETRY%${GROUP}`] },
      { label: `删除消费组 ${GROUP}`, args: ["deleteSubscriptionGroup", "-n", NAMESRV, "-g", GROUP] },
      { label: `重建 topic ${TOPIC}`, args: ["updateTopic", "-n", NAMESRV, "-c", CLUSTER, "-t", TOPIC] },
      // 用当前时间戳而不是 -1：部分版本的 mqadmin 会把 -1 当成选项解析
      { label: `位点重置到当前`, args: ["resetOffsetByTime", "-n", NAMESRV, "-g", GROUP, "-t", TOPIC, "-s", String(Date.now())] },
    ];

    let mqFailed = 0;
    for (const task of tasks) {
      const result = mqadmin(task.args);
      if (result.ok) {
        mqOk += 1;
        console.log(green(`  ${task.label}`));
        continue;
      }
      // 只有「对象本来就不存在」才算正常跳过；其它一律按失败展示，不能掩盖真实错误
      if (isBenignMqError(result.err)) {
        console.log(gray(`  ${task.label}（跳过: ${brief(result.err, 1)}）`));
      } else {
        mqFailed += 1;
        console.log(yellow(`  ${task.label} 失败: ${brief(result.err)}`));
      }
    }

    if (mqFailed > 0) {
      console.log(yellow(`\n  ${mqFailed} 条 MQ 命令失败，先确认 mqadmin 的真实报错：`));
      console.log(gray(`  docker exec ${BROKER_CONTAINER} sh -c "mqadmin deleteTopic -n ${NAMESRV} -c ${CLUSTER} -t ${TOPIC}; echo EXIT=$?"`));
      console.log(gray(`  docker exec ${BROKER_CONTAINER} sh -c "ls /home/rocketmq/rocketmq-4.9.7/bin/mqadmin"`));
    }
    mqFailCount = mqFailed;
  }

  // ---------------------------------------------------------- 汇总
  console.log(`\n${cyan("===")} 完成`);
  console.log(`  表:     ${truncated}`);
  console.log(`  Redis:  ${redisDeleted >= 0 ? redisDeleted : "-"}`);
  console.log(`  MQ:     ${mqOk} 条成功${mqFailCount > 0 ? `，${mqFailCount} 条失败` : ""}`);
  console.log(gray("\n提示：清库后 Redis 里的库存门槛 key 也没了，下一笔下单会跳过闸门（fail-open），"));
  console.log(gray("      对账任务会在一个周期内重新预热；新数据直接重新建商品即可。"));
}

// 删除不存在的 topic / 消费组、重置不存在的组位点，都属于幂等空操作
function isBenignMqError(text: string): boolean {
  return /not exist|not online|no such topic|topic not exist|subscription group not exist/i.test(text);
}

// 失败详情最多显示 4 行，避免 JVM 堆栈刷屏
function brief(text: string, maxLines = 4): string {
  const lines = text
    .split(/\r?\n/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
  return lines.slice(0, maxLines).join("\n                  ");
}

try {
  main();
} catch (error) {
  console.log(red(`清库异常: ${String(error)}`));
  process.exit(1);
}
