import { useEffect, useState } from "react";

// EIP-6963 multi-injected-provider discovery. Every installed wallet announces
// itself, so we can let the user pick instead of grabbing window.ethereum blind.
export function useWallets() {
  const [wallets, setWallets] = useState<any[]>([]);
  useEffect(() => {
    const found = new Map();
    const onAnnounce = (e) => {
      const d = e.detail;
      found.set(d.info.uuid, d);
      setWallets([...found.values()]);
    };
    window.addEventListener("eip6963:announceProvider", onAnnounce);
    window.dispatchEvent(new Event("eip6963:requestProvider"));
    return () => window.removeEventListener("eip6963:announceProvider", onAnnounce);
  }, []);
  return wallets;
}

// Read-only: we only ever ask for the account list, never sign.
export async function requestAddress(provider) {
  const p = provider || window.ethereum;
  if (!p) throw new Error("No wallet provider found.");
  const [addr] = await p.request({ method: "eth_requestAccounts" });
  return addr;
}
