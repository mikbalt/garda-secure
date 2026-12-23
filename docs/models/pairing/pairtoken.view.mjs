export const title = "Pair QR (D-194): scan, Setujui, login - the issuer's device and a WhatsApp copy";
const who = (w) => (w === "legit" ? "right device" : "WhatsApp copy");
export const state = (v) => {
  switch (v.tok) {
    case "open": return "QR on screen";
    case "expired": return "QR expired (10 min)";
    case "cancelled": return "QR closed by issuer";
    case "denied": return "Rejected by issuer (Tolak)";
    case "approvalExpired": return "No Setujui in time";
    case "scanned": return `Waiting for Setujui (${who(v.winner)})`;
  }
  if (v.cred === "revoked") return `Revoked (${who(v.winner)})`;
  const holds = v.cred === "active" && (v.held[v.winner] || []).includes(v.gen);
  return holds ? `Paired (${who(v.winner)})` : `Approved (${who(v.winner)}), login on its way`;
};
export const group = (v) =>
  v.tok === "open" || v.tok === "scanned" ? "open"
  : v.tok !== "approved" || v.cred === "revoked" ? "dead"
  : v.winner === "legit" ? "good" : "bad";
export const colors = { open: "blue", good: "teal", bad: "orange", dead: "tan" };
export const step = (a, f, t) => {
  switch (a) {
    case "Scan": return t.winner === "legit" ? "the right device scans first" : "the WhatsApp copy scans first";
    case "IssuerApproves": return "issuer taps Setujui [within 5 min]";
    case "IssuerDenies": return "issuer taps Tolak";
    case "Collect": return f.gen === 0 ? "the device fetches its login" : "the device fetches again with its install id";
    case "Deliver": return "the login arrives";
    case "LoseResponse": return "the network drops the answer";
    case "Tick":
      if (f.tok === "open" && t.tok === "expired") return "10 minutes pass";
      if (f.tok === "scanned" && t.tok === "approvalExpired") return "5 minutes pass without Setujui";
      return null;
    case "IssuerClosesModal": return "issuer closes the QR";
    case "IssuerRevokesDevice": return "issuer revokes the device";
    default: return null;
  }
};
