// Used by npm templates and Web proxy scripts in an offline release.
const path = require("path");
const fs = require("fs");
const { createHash } = require("crypto");
const platform = process.platform === "win32" ? "windows" : process.platform;
const arch = process.arch === "x64" ? "amd64" : process.arch === "arm" && Number(process.config.variables.arm_version) >= 7 ? "armv7" : process.arch;
const host = platform + "-" + arch;
const project = path.join(__dirname, "..", "tarsc.lock");
const spec = JSON.parse(fs.readFileSync(fs.existsSync(project) ? project : path.join(__dirname, "tarsc.lock"), "utf8"));
const { TARSC_EXECUTABLE, TARSC_BIN } = process.env;
if (TARSC_EXECUTABLE && TARSC_BIN && TARSC_EXECUTABLE !== TARSC_BIN) {
    throw Error("Conflicting TARSC_EXECUTABLE and TARSC_BIN");
}
let tool = TARSC_EXECUTABLE || TARSC_BIN || path.join(__dirname, host, platform === "windows" ? "tarsc.exe" : "tarsc");
if (!path.isAbsolute(tool)) throw Error("Expected absolute tarsc path");
if (!TARSC_EXECUTABLE && !TARSC_BIN) {
    const lock = path.join(__dirname, "tarsc.lock");
    const entry = JSON.parse(fs.readFileSync(lock, "utf8")).platforms[host];
    if (!entry || createHash("sha256").update(fs.readFileSync(tool)).digest("hex") !== entry.binary_sha256) {
        throw Error("Bundled tarsc SHA256 mismatch");
    }
    tool = require("child_process").execFileSync(tool, ["share", "--lock", fs.existsSync(project) ? project : lock], {encoding:"utf8"}).trim();
}
if (!spec.platforms[host] || createHash("sha256").update(fs.readFileSync(tool)).digest("hex") !== spec.platforms[host].binary_sha256) {
    throw Error("Missing or mismatched locked tarsc for " + host);
}
module.exports = tool;
if (require.main === module) process.stdout.write(tool);
