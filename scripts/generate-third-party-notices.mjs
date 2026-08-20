#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const outputPath = path.join(root, "THIRD_PARTY_NOTICES.md");
const checkOnly = process.argv.includes("--check");
const gocoonModule = "github.com/TONresistor/gocoon";
const gocoonVersion = "v0.2.1";
const licenseName = /^(licen[cs]e|copying|notice)([-._].*)?$/i;
function licenseFiles(dir, fallbackDir = "") {
    const choose = (candidate) => {
        if (!candidate || !fs.existsSync(candidate))
            return [];
        return fs.readdirSync(candidate)
            .filter((name) => licenseName.test(name) && fs.statSync(path.join(candidate, name)).isFile())
            .sort()
            .map((name) => ({ name, body: fs.readFileSync(path.join(candidate, name), "utf8") }));
    };
    const direct = choose(dir);
    return direct.length > 0 ? direct : choose(fallbackDir);
}
const manualGoLicenses = new Map([
    [
        "github.com/mattn/go-localereader",
        path.join(root, "third_party_licenses/github.com_mattn_go-localereader-LICENSE"),
    ],
]);
function normalize(body) {
    return body.replaceAll("\r\n", "\n").replaceAll("\r", "\n").trimEnd();
}
function appendPackage(out, title, metadata, files) {
    out.push(`### ${title}`, "", ...metadata, "");
    for (const file of files) {
        out.push(`#### ${file.name}`, "", "-----", normalize(file.body), "-----", "");
    }
}
const out = [
    "# Third-party notices",
    "",
    "This file accompanies binary and container distributions of gocoon-agent.",
    "It is generated deterministically from the Go dependency graph; do not edit it by hand.",
    "",
    "The project license and COCOON-specific attribution remain in `LICENSE` and",
    "`NOTICE`. The texts below cover linked Go modules included in the CLI binary.",
    "",
    "## Go modules",
    "",
];
const goTemplate = "{{with .Module}}{{if ne .Main true}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}";
const targets = ["darwin", "linux", "windows"];
const goLines = new Set();
function collectGoDependencies(cwd, packages) {
    for (const goos of targets) {
        const lines = execFileSync("go", ["list", "-mod=readonly", "-deps", "-f", goTemplate, ...packages], {
            cwd,
            encoding: "utf8",
            env: { ...process.env, GOOS: goos, GOARCH: "amd64", CGO_ENABLED: "0" },
        }).split("\n").filter(Boolean);
        for (const line of lines)
            goLines.add(line);
    }
}
collectGoDependencies(root, ["./cmd/gocoon-agent"]);
const gocoonDownload = JSON.parse(execFileSync("go", ["mod", "download", "-json", `${gocoonModule}@${gocoonVersion}`], { cwd: root, encoding: "utf8" }));
if (!gocoonDownload.Dir)
    throw new Error(`could not download ${gocoonModule}@${gocoonVersion}`);
collectGoDependencies(gocoonDownload.Dir, ["./cmd/gocoon", "./cmd/gocoon-runner"]);
for (const line of [...goLines].sort()) {
    const [name, version, dir] = line.split("\t");
    let files = licenseFiles(dir);
    const manual = manualGoLicenses.get(name);
    if (files.length === 0 && manual) {
        files = [{ name: "LICENSE", body: fs.readFileSync(manual, "utf8") }];
    }
    if (files.length === 0)
        throw new Error(`no license/notice file found for Go module ${name}@${version}`);
    const metadata = [`Module: ${name}`];
    if (manual)
        metadata.push("License source: upstream README declaration and repository LICENSE.");
    appendPackage(out, `${name} ${version}`, metadata, files);
}
const generated = `${out.join("\n").trimEnd()}\n`;
if (checkOnly) {
    if (!fs.existsSync(outputPath) || fs.readFileSync(outputPath, "utf8") !== generated) {
        console.error("THIRD_PARTY_NOTICES.md is stale; run: node scripts/generate-third-party-notices.mjs");
        process.exit(1);
    }
    console.log("THIRD_PARTY_NOTICES.md is current");
}
else {
    fs.writeFileSync(outputPath, generated);
    console.log(`wrote ${path.relative(root, outputPath)}`);
}
