// Installs @zerohttp/client from the zerohttp Go module dependency.
//
// The TypeScript runtime is source-only and not published to npm, so it is not
// a package.json dependency. The runtime source ships in the zerohttp module,
// which go.mod already pins. Copy it into node_modules and compile it there so
// generated clients can import the package normally.

import { execFileSync } from "node:child_process"
import { chmodSync, cpSync, existsSync, mkdirSync, readdirSync, rmSync } from "node:fs"
import path from "node:path"

const webRoot = path.resolve(import.meta.dirname, "..")
const repoRoot = path.dirname(webRoot)
const packageDir = path.join(webRoot, "node_modules", "@zerohttp", "client")

const source = process.env.ZEROHTTP_CLIENT_DIR ?? moduleRuntimeDir()
if (!source) {
  throw new Error("install-client-runtime: set ZEROHTTP_CLIENT_DIR or make go available")
}

if (existsSync(packageDir)) {
  makeWritable(packageDir)
  rmSync(packageDir, { recursive: true, force: true })
}
mkdirSync(packageDir, { recursive: true })

for (const name of ["src", "package.json", "tsconfig.json"]) {
  cpSync(path.join(source, name), path.join(packageDir, name), { recursive: true })
}
const license = [path.join(source, "LICENSE"), path.join(source, "..", "..", "..", "LICENSE")].find(existsSync)
if (license) cpSync(license, path.join(packageDir, "LICENSE"))
// The Go module cache is read-only. npm needs to replace this directory on the
// next install, and tsc needs to create dist here.
makeWritable(packageDir)

const tsc = path.join(webRoot, "node_modules", ".bin", process.platform === "win32" ? "tsc.cmd" : "tsc")
execFileSync(tsc, ["-p", path.join(packageDir, "tsconfig.json")], { stdio: "inherit" })

function makeWritable(dir) {
  chmodSync(dir, 0o755)
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const entryPath = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      makeWritable(entryPath)
    } else {
      chmodSync(entryPath, 0o644)
    }
  }
}

// The source package points its entry points at dist, which the build above
// just created in packageDir.
function moduleRuntimeDir() {
  try {
    // `go list -m` reports an empty Dir for a module that is not in the module
    // cache yet, which is the case on a fresh CI checkout. `go mod download
    // -json` fetches the module and reports the extracted directory in one step.
    const info = JSON.parse(
      execFileSync("go", ["mod", "download", "-json", "go.zerohttp.dev/zerohttp/v2"], {
        cwd: repoRoot,
        encoding: "utf8",
      }),
    )
    if (info.Error || !info.Dir) return ""
    return path.join(info.Dir, "openapi", "clientgen", "tsclient")
  } catch {
    return ""
  }
}
