import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";

const root = new URL("../src", import.meta.url).pathname;
const missing = [];

function walk(dir) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) walk(path);
    else if (path.endsWith(".tsx")) check(path);
  }
}

function check(path) {
  const source = readFileSync(path, "utf8");
  for (const match of source.matchAll(/<img\b[^>]*>/gs)) {
    if (!match[0].includes("decoding=\"async\"")) {
      const line = source.slice(0, match.index).split("\n").length;
      missing.push(`${relative(root, path)}:${line}`);
    }
  }
}

walk(root);

if (missing.length > 0) {
  console.error("Every <img> needs decoding=\"async\":");
  for (const item of missing) console.error(`  ${item}`);
  process.exit(1);
}
console.log("image decoding check passed");
