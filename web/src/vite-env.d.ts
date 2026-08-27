/// <reference types="vite/client" />

// Injected wallet providers (MetaMask, Rabby, …) attach to window.ethereum.
interface Window {
  ethereum?: any;
}
