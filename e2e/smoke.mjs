// End-to-end smoke test: drives the real app in a headless browser.
//
//   1. start the API and the frontend (see the README)
//   2. cd e2e && npm install && npx playwright install chromium
//   3. node smoke.mjs
//
// It signs up two users, uploads, searches, renames, shares, opens a public
// link as a guest, and walks through the admin pages. Screenshots go to shots/.
import * as playwright from "playwright";
import fs from "node:fs";

fs.mkdirSync("shots", { recursive: true });

// Where the app is running. The app must be able to reach the API at /api.
const BASE = process.env.APP_URL ?? "http://localhost:5173";
const ADMIN_EMAIL = process.env.ADMIN_EMAIL ?? "admin@example.com";
// Leave ADMIN_PASSWORD unset to skip the admin pages.
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD;
const stamp = Date.now();
const alice = { name: "Alice Liddell", email: `alice${stamp}@example.com`, password: "password-123" };
const bob = { name: "Bob Stone", email: `bob${stamp}@example.com`, password: "password-123" };
const results = [];
const problems = [];

function check(name, ok, detail = "") {
  results.push(`${ok ? "PASS" : "FAIL"}  ${name}${detail ? "  -- " + detail : ""}`);
}

// BROWSER=firefox or BROWSER=webkit runs the same checks in another engine.
const engine = process.env.BROWSER ?? "chromium";
const browser = await playwright[engine].launch();

async function newPage(opts = {}) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, acceptDownloads: true, ...opts });
  const page = await ctx.newPage();
  page.on("console", (m) => {
    if (m.type() === "error" && !/status of 40[0-9]/.test(m.text())) problems.push(`console: ${m.text().slice(0, 300)}`);
  });
  page.on("pageerror", (e) => problems.push(`pageerror: ${String(e).slice(0, 300)}`));
  page.on("response", (r) => {
    if (r.status() >= 500) problems.push(`HTTP ${r.status()} ${r.url()}`);
  });
  return { ctx, page };
}

async function signup(page, u) {
  await page.goto(BASE + "/signup");
  await page.getByLabel("Name").fill(u.name);
  await page.getByLabel("Email").fill(u.email);
  await page.getByLabel("Password").fill(u.password);
  await page.getByRole("button", { name: "Create account" }).click();
  await page.waitForURL("**/home");
}

async function login(page, email, password) {
  await page.goto(BASE + "/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  // Normally the home page; after being sent to sign in from another page,
  // the app returns there instead.
  await page.waitForURL((url) => !url.pathname.startsWith("/login"));
}

// Rows are the default layout, which is what the table assertions below use.
const FILES = BASE + "/files";

try {
  // --- landing
  const guest = await newPage();
  await guest.page.goto(BASE + "/");
  await guest.page.getByRole("heading", { level: 1 }).waitFor();
  await guest.page.screenshot({ path: "shots/01-landing.png" });
  await guest.page.locator('input[type=file]').setInputFiles(["fixtures/report.txt", "fixtures/report-copy.txt"]);
  await guest.page.getByText("Same fingerprint as a file above").waitFor({ timeout: 5000 });
  check("landing: fingerprint demo detects a duplicate", true);
  await guest.page.screenshot({ path: "shots/02-landing-demo.png" });

  // --- bob exists first, so alice can share with him
  const b = await newPage();
  await signup(b.page, bob);
  check("signup lands on the home page", b.page.url().endsWith("/home"));

  // --- alice
  const a = await newPage();
  await a.page.goto(BASE + "/files");
  await a.page.waitForURL("**/login");
  check("signed-out visit to /files redirects to sign in", true);

  await a.page.goto(BASE + "/login");
  await a.page.getByLabel("Email").fill(alice.email);
  await a.page.getByLabel("Password").fill("whatever-123");
  await a.page.getByRole("button", { name: "Sign in" }).click();
  await a.page.getByRole("alert").waitFor();
  check("wrong sign-in shows an error", (await a.page.getByRole("alert").innerText()).includes("Incorrect email or password"));

  await signup(a.page, alice);
  await a.page.getByText("Your vault is empty").waitFor();
  await a.page.goto(FILES);
  await a.page.getByText("No files yet").waitFor();
  await a.page.screenshot({ path: "shots/03-files-empty.png" });

  // upload three files, two with identical contents, through the upload dialog
  await a.page.getByRole("button", { name: "Upload files" }).first().click();
  await a.page.getByRole("dialog").locator('input[type=file]').setInputFiles(["fixtures/report.txt", "fixtures/report-copy.txt", "fixtures/notes.md"]);
  await a.page.getByRole("button", { name: "Upload 3 files", exact: true }).click();
  await a.page.getByText("3 of 3 uploaded").waitFor({ timeout: 15000 });
  const dedupNote = await a.page.getByText("Already stored. No extra space used.").count();
  // At least one: report-copy.txt has the same bytes as report.txt. (More if
  // an earlier run already stored these files for another user.)
  check("upload: duplicate content is reported as already stored", dedupNote >= 1, `notes=${dedupNote}`);
  await a.page.getByRole("row").nth(3).waitFor();
  check("file list shows 3 files", (await a.page.locator("tbody tr").count()) === 3);
  await a.page.screenshot({ path: "shots/04-files-uploaded.png" });
  await a.page.getByRole("button", { name: "Dismiss" }).click();

  // search
  await a.page.getByLabel("Search files by name").fill("notes");
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 1);
  check("search narrows the list and updates the URL", a.page.url().includes("q=notes"));
  await a.page.getByRole("button", { name: "Clear filters" }).click();
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 3);

  // type filter
  await a.page.getByLabel("Filter by type").click();
  await a.page.getByRole("option", { name: "Images" }).click();
  await a.page.getByText("No files match these filters").waitFor();
  check("type filter: no images", true);
  await a.page.getByRole("button", { name: "Clear filters" }).click();
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 3);

  // sort by name
  await a.page.getByRole("button", { name: "Name" }).click();
  await a.page.waitForFunction(() => document.querySelector("tbody tr button[title]")?.textContent === "notes.md");
  check("sort by name puts notes.md first", true);

  // rename
  await a.page.getByRole("button", { name: "Actions for notes.md" }).click();
  await a.page.getByRole("menuitem", { name: "Rename" }).click();
  await a.page.locator("#rename-input").fill("meeting-notes.md");
  await a.page.getByRole("dialog").getByRole("button", { name: "Rename" }).click();
  await a.page.getByText("meeting-notes.md").first().waitFor();
  check("rename", true);

  // download own file
  await a.page.getByRole("button", { name: "Actions for report.txt" }).click();
  const [dl] = await Promise.all([a.page.waitForEvent("download"), a.page.getByRole("menuitem", { name: "Download" }).click()]);
  const dlPath = await dl.path();
  check("download returns the uploaded bytes", fs.readFileSync(dlPath, "utf8") === fs.readFileSync("fixtures/report.txt", "utf8"), dl.suggestedFilename());

  // share with bob + public link
  await a.page.getByRole("button", { name: "Actions for report.txt" }).click();
  await a.page.getByRole("menuitem", { name: "Share" }).click();
  await a.page.getByLabel("Add a person by email").fill("nobody-here@example.com");
  await a.page.getByRole("button", { name: "Share", exact: true }).click();
  await a.page.getByText("No ByteSafe account uses that email").waitFor();
  check("sharing with an unknown email explains why", true);
  await a.page.getByLabel("Add a person by email").fill(bob.email);
  await a.page.getByRole("button", { name: "Share", exact: true }).click();
  await a.page.getByRole("dialog").getByText(bob.email).first().waitFor();
  check("share with a person: appears under people with access", true);
  if (engine === "chromium") await a.ctx.grantPermissions(["clipboard-read", "clipboard-write"]);
  await a.page.getByRole("button", { name: "Create public link" }).click();
  await a.page.getByText("Public link is on").waitFor();
  const link = await a.page.getByLabel("Public link").inputValue();
  check("public link has the /s/<id> form", /\/s\/[0-9a-f-]{36}$/.test(link), link);
  await a.page.screenshot({ path: "shots/05-share-dialog.png" });
  await a.page.keyboard.press("Escape");
  await a.page.locator("tbody").getByText("Public", { exact: true }).last().waitFor();

  // reload: session must survive through the refresh cookie
  await a.page.reload();
  await a.page.getByRole("heading", { name: "My files" }).waitFor();
  await a.page.locator("tbody tr").first().waitFor();
  check("reload keeps the user signed in (refresh cookie)", (await a.page.locator("tbody tr").count()) === 3);

  // guest opens the public link
  await guest.page.goto(link);
  await guest.page.getByRole("heading", { name: "report.txt" }).waitFor();
  await guest.page.screenshot({ path: "shots/06-public-link.png" });
  const [gdl] = await Promise.all([guest.page.waitForEvent("download"), guest.page.getByRole("link", { name: "Download" }).click()]);
  check("guest downloads through the public link", fs.readFileSync(await gdl.path(), "utf8").startsWith("quarterly numbers"));

  // bob sees the shared file
  await b.page.goto(BASE + "/shared");
  await b.page.getByText("report.txt").first().waitFor();
  check("recipient sees the file under Shared with me", (await b.page.getByText("Alice Liddell").count()) > 0);
  await b.page.screenshot({ path: "shots/07-shared-with-me.png" });
  await b.page.goto(BASE + "/admin");
  await b.page.waitForURL("**/home");
  check("non-admin is kept out of /admin", true);
  await b.page.goto(BASE + "/explore");
  await b.page.getByText("report.txt").first().waitFor();
  check("public files page lists the public file", true);

  // upload one more file as public, straight from the dialog
  fs.writeFileSync("fixtures/flyer.txt", `flyer ${stamp}\n`);
  await a.page.getByRole("button", { name: "Upload files" }).first().click();
  await a.page.getByRole("dialog").locator('input[type=file]').setInputFiles(["fixtures/flyer.txt"]);
  await a.page.getByRole("dialog").getByText("Public", { exact: true }).click();
  await a.page.getByRole("button", { name: "Upload 1 file as public" }).click();
  await a.page.getByText("Uploaded as public").waitFor({ timeout: 15000 });
  await a.page.getByRole("button", { name: "Dismiss" }).click();
  await a.page.getByRole("button", { name: "Actions for flyer.txt" }).click();
  await a.page.getByRole("menuitem", { name: "Delete" }).click();
  await a.page.getByRole("button", { name: "Delete file" }).click();
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 3);
  check("upload as public from the dialog, then delete it", true);

  // search from the top bar, from another page
  await a.page.goto(BASE + "/settings");
  await a.page.getByLabel("Search my files").fill("report-copy");
  await a.page.keyboard.press("Enter");
  await a.page.waitForURL("**/files?q=report-copy");
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 1);
  check("top-bar search opens My files filtered", true);
  await a.page.getByRole("button", { name: "Clear filters" }).click();
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 3);

  // grid layout and the preview dialog
  await a.page.getByRole("button", { name: "Grid view" }).click();
  await a.page.getByRole("button", { name: "Open report.txt" }).click();
  await a.page.getByRole("dialog").locator("pre").waitFor();
  check("grid view opens a text preview", (await a.page.getByRole("dialog").locator("pre").innerText()).startsWith("quarterly numbers"));
  await a.page.getByRole("dialog").getByRole("button", { name: "Close" }).click();
  await a.page.getByRole("button", { name: "List view" }).click();

  // bulk: select all, make private
  await a.page.getByLabel("Select all files on this page").click();
  await a.page.getByText("3 selected").waitFor();
  await a.page.screenshot({ path: "shots/08-bulk-selected.png" });
  await a.page.getByRole("button", { name: "Make private" }).click();
  await a.page.getByText("made private").waitFor();
  await guest.page.goto(link);
  await guest.page.getByText("This link no longer works").waitFor();
  check("after Make private the public link is dead", true);

  // settings
  await a.page.goto(BASE + "/settings");
  await a.page.getByText("Saved by deduplication").waitFor();
  await a.page.screenshot({ path: "shots/09-settings.png", fullPage: true });
  await a.page.getByLabel("Current password").fill(alice.password);
  await a.page.getByLabel("New password").fill("new-password-456");
  await a.page.getByRole("button", { name: "Change password" }).click();
  await a.page.getByText("Password changed").waitFor();
  check("change password", true);

  // delete one
  await a.page.goto(FILES);
  await a.page.getByRole("button", { name: "Actions for report-copy.txt" }).click();
  await a.page.getByRole("menuitem", { name: "Delete" }).click();
  await a.page.getByRole("button", { name: "Delete file" }).click();
  await a.page.waitForFunction(() => document.querySelectorAll("tbody tr").length === 2);
  check("delete with confirmation", true);

  // sign out
  await a.page.getByRole("button", { name: "Account menu" }).click();
  await a.page.getByRole("menuitem", { name: "Sign out" }).click();
  await a.page.waitForURL("**/login");
  await a.page.goto(BASE + "/files");
  await a.page.waitForURL("**/login");
  check("sign out ends the session", true);
  await login(a.page, alice.email, "new-password-456");
  check("sign in with the new password", true);

  if (ADMIN_PASSWORD) {
    // admin
    const ad = await newPage();
    await login(ad.page, ADMIN_EMAIL, ADMIN_PASSWORD);
    await ad.page.goto(BASE + "/admin");
    await ad.page.getByText("Uploads per day").waitFor();
    await ad.page.waitForTimeout(600);
    await ad.page.screenshot({ path: "shots/10-admin-overview.png", fullPage: true });
    check("admin overview renders", true);
    await ad.page.goto(BASE + "/admin/users");
    await ad.page.getByText(bob.email).waitFor();
    await ad.page.screenshot({ path: "shots/11-admin-users.png" });
    await ad.page.getByRole("button", { name: "Actions for Bob Stone" }).first().click();
    await ad.page.getByRole("menuitem", { name: "Make admin" }).click();
    await ad.page.getByRole("button", { name: "Make admin" }).click();
    await ad.page.getByText("Bob Stone is now an admin").waitFor();
    check("admin promotes a user", true);
    await ad.page.goto(BASE + "/admin/files");
    await ad.page.getByText("meeting-notes.md").first().waitFor();
    await ad.page.screenshot({ path: "shots/12-admin-files.png" });
    await ad.page.getByRole("button", { name: "Actions for meeting-notes.md" }).first().click();
    await ad.page.getByRole("menuitem", { name: "Delete file" }).click();
    await ad.page.getByRole("button", { name: "Delete file" }).click();
    await ad.page.getByText("File deleted").waitFor();
    check("admin deletes a file", true);

    // dark theme
    await ad.page.getByRole("button", { name: /Switch to dark theme|Switch to light theme/ }).click();
    await ad.page.goto(BASE + "/admin");
    await ad.page.getByText("Uploads per day").waitFor();
    await ad.page.waitForTimeout(600);
    await ad.page.screenshot({ path: "shots/13-admin-dark.png", fullPage: true });
  } else {
    results.push("SKIP  admin pages (ADMIN_PASSWORD not set)");
  }

  // mobile
  const m = await newPage({ viewport: { width: 390, height: 780 }, ...(engine === "firefox" ? {} : { isMobile: true }) });
  await login(m.page, alice.email, "new-password-456");
  await m.page.goto(BASE + "/files");
  await m.page.getByRole("heading", { name: "My files" }).waitFor();
  await m.page.screenshot({ path: "shots/14-mobile-files.png" });
  const overflow = await m.page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  check("mobile: no horizontal scroll", overflow <= 0, `overflow=${overflow}px`);
} catch (err) {
  results.push(`FAIL  script stopped: ${String(err).split("\n").slice(0, 6).join(" | ")}`);
  const pages = browser.contexts().flatMap((c) => c.pages());
  await Promise.all(pages.map((p, i) => p.screenshot({ path: `shots/zz-failure-${i}.png` }).catch(() => {})));
}

await browser.close();
console.log(results.join("\n"));
console.log("\nproblems:", problems.length ? "\n" + [...new Set(problems)].join("\n") : "none");
process.exit(results.some((r) => r.startsWith("FAIL")) || problems.length ? 1 : 0);
