/** @type {import('next').NextConfig} */

// Proxy /api/chat/* to the chat service. Keeps the browser on one origin (no
// CORS) and lets us point at a different backend per environment via CHAT_API_URL.

const nextConfig = {
  output: "standalone", // self-contained server for a small Docker image
};

export default nextConfig;
