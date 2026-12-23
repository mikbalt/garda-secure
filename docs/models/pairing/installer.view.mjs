export const title = "install.sh (D-197): phases, failures and re-runs";
const names = ["", "Writing .env", "Getting the Let's Encrypt cert", "Starting the stack", "Waiting for health",
  "Creating the owner account", "Finishing"];
export const state = (v) => {
  if (v.pc !== 0) return ["Running", names[v.pc]];
  if (v.exit === "ok") return ["Stopped", "Installed"];
  if (v.cert === "none") return ["Stopped", "Stopped before the certificate"];
  return ["Stopped", v.healthy && v.owner === "seeded" ? "Stopped early, installed before" : "Stopped early"];
};
export const group = (v) => (v.pc !== 0 ? "running" : v.exit === "ok" ? "done" : "failed");
export const colors = { running: "blue", done: "teal", failed: "orange" };
export const step = (a, f, t) => ({
  StepEnv: f.env === "absent" ? "creates .env" : "keeps the existing .env",
  AcmeOk: "Let's Encrypt issues the cert",
  AcmeFails: "Let's Encrypt fails [DNS or port 80]",
  AcmeSkip: "the cert is already there",
  StepUp: "next step",
  HealthOk: "health checks pass",
  HealthFails: "health checks time out",
  StepOwner: f.owner === "absent" ? "creates the owner account" : "account exists, keeps it",
  Finish: "prints the summary",
  Crash: "the run is cut off",
  Rerun: "the vendor runs install.sh again",
  Idle: null,
}[a] ?? null);
