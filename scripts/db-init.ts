/**
 * 初始化 MySQL：确保容器在运行，并按文件名顺序导入 deploy/sql/*.sql（幂等）
 *
 * 准备：
 *   cd scripts
 *   npm install
 *
 * 运行：
 *   npx ts-node --transpile-only db-init.ts
 *   npm run db:init
 *
 * 参数：
 *   --container mall-mysql
 *   --root-password 123456
 *   --no-seed    跳过演示数据（004_seed.sql）和演示管理员（008_admin_seed.sql），
 *                用于预发/临时库；正式生产请使用带版本记录和回滚能力的迁移工具。默认包含 seed，方便本地联调。
 */

import { spawnSync } from "child_process";
import { existsSync, readdirSync, readFileSync } from "fs";
import { join, resolve } from "path";

const argv = process.argv.slice(2);

function argValue(name: string, fallback: string): string {
  const index = argv.indexOf(`--${name}`);
  if (index !== -1 && argv[index + 1]) {
    return argv[index + 1];
  }
  const inline = argv.find((item) => item.startsWith(`--${name}=`));
  return inline ? inline.slice(name.length + 3) : fallback;
}

const CONTAINER = argValue("container", "mall-mysql");
const ROOT_PASSWORD = argValue("root-password", "123456");
const NO_SEED = argv.includes("--no-seed");

// 这两个文件是演示数据/演示管理员，不属于 schema migration。
const SEED_FILES = new Set(["004_seed.sql", "008_admin_seed.sql"]);

// ts-node 以 CommonJS 编译，__dirname 可用
const projectRoot = resolve(__dirname, "..");
const sqlDir = join(projectRoot, "deploy", "sql");
const composeFile = join(projectRoot, "deploy", "docker-compose.yml");

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const cyan = (text: string): string => paint(36, text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const yellow = (text: string): string => paint(33, text);

interface RunResult {
  ok: boolean;
  stdout: string;
  stderr: string;
}

function run(command: string, args: string[], input?: string): RunResult {
  const result = spawnSync(command, args, { input, encoding: "utf8" });
  if (result.error) {
    return { ok: false, stdout: "", stderr: String(result.error) };
  }
  return {
    ok: result.status === 0,
    stdout: result.stdout || "",
    stderr: result.stderr || "",
  };
}

function isContainerRunning(): boolean {
  const result = run("docker", ["inspect", "-f", "{{.State.Running}}", CONTAINER]);
  return result.ok && result.stdout.trim() === "true";
}

function sleep(ms: number): Promise<void> {
  return new Promise((done) => setTimeout(done, ms));
}

async function main(): Promise<void> {
  const docker = run("docker", ["--version"]);
  if (!docker.ok) {
    console.error(red("未检测到 docker，请先安装并启动 Docker Desktop"));
    process.exit(2);
  }

  if (!isContainerRunning()) {
    console.log(yellow(`容器 ${CONTAINER} 未运行，正在启动...`));
    const up = run("docker", ["compose", "-f", composeFile, "up", "-d"]);
    if (up.stdout) {
      process.stdout.write(up.stdout);
    }
    if (up.stderr) {
      process.stderr.write(up.stderr);
    }
    if (!up.ok) {
      console.error(red("docker compose 启动失败"));
      process.exit(1);
    }

    process.stdout.write("等待 MySQL 就绪");
    let ready = false;
    for (let attempt = 0; attempt < 30; attempt += 1) {
      await sleep(2000);
      process.stdout.write(".");
      const ping = run("docker", [
        "exec",
        CONTAINER,
        "mysqladmin",
        "ping",
        "-uroot",
        `-p${ROOT_PASSWORD}`,
        "--silent",
      ]);
      if (ping.ok) {
        ready = true;
        break;
      }
    }
    process.stdout.write("\n");
    if (!ready) {
      console.error(red("MySQL 启动超时（60s）"));
      process.exit(1);
    }
  }

  if (!existsSync(sqlDir)) {
    console.error(red(`未找到 SQL 目录：${sqlDir}`));
    process.exit(1);
  }

  const files = readdirSync(sqlDir)
    .filter((file) => file.endsWith(".sql") && (!NO_SEED || !SEED_FILES.has(file)))
    .sort();

  if (files.length === 0) {
    console.error(red(`目录下没有 .sql 文件：${sqlDir}`));
    process.exit(1);
  }

  for (const file of files) {
    const fullPath = join(sqlDir, file);
    process.stdout.write(`导入 ${file} ... `);
    const sql = readFileSync(fullPath, "utf8");
    const imported = run(
      "docker",
      [
        "exec",
        "-i",
        CONTAINER,
        "mysql",
        "-uroot",
        `-p${ROOT_PASSWORD}`,
        // 显式指定字符集：否则客户端可能按 latin1 解析，中文会变成乱码
        "--default-character-set=utf8mb4",
      ],
      sql,
    );
    if (!imported.ok) {
      console.log(red("失败"));
      if (imported.stderr.trim()) {
        console.error(imported.stderr.trim());
      }
      process.exit(1);
    }
    console.log(green("OK"));
  }

  console.log(cyan("\n当前 mall 库的表："));
  const tables = run("docker", [
    "exec",
    CONTAINER,
    "mysql",
    "-uroot",
    `-p${ROOT_PASSWORD}`,
    "--default-character-set=utf8mb4",
    "-e",
    "SHOW TABLES FROM mall;",
  ]);
  process.stdout.write(tables.stdout);
}

main().catch((error: unknown) => {
  console.error(red(`脚本异常: ${String(error)}`));
  process.exit(1);
});
