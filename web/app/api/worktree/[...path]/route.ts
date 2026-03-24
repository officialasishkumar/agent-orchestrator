import { NextRequest } from "next/server";

const DEFAULT_BACKEND = "http://127.0.0.1:52291";

export async function GET(req: NextRequest, ctx: { params: Promise<{ path: string[] }> }) {
  return proxy(req, ctx);
}

export async function POST(req: NextRequest, ctx: { params: Promise<{ path: string[] }> }) {
  return proxy(req, ctx);
}

export async function DELETE(req: NextRequest, ctx: { params: Promise<{ path: string[] }> }) {
  return proxy(req, ctx);
}

export async function OPTIONS() {
  return new Response(null, { status: 204 });
}

async function proxy(req: NextRequest, ctx: { params: Promise<{ path: string[] }> }) {
  const backendBase = resolveBackendBase();
  const { path } = await ctx.params;
  const targetPath = path.join("/");
  const incomingURL = new URL(req.url);

  const targetURL = new URL(`${backendBase}/api/${targetPath}`);
  targetURL.search = incomingURL.search;

  const headers = new Headers();
  const contentType = req.headers.get("content-type");
  if (contentType) {
    headers.set("content-type", contentType);
  }

  let body: string | undefined;
  if (req.method !== "GET" && req.method !== "HEAD" && req.method !== "OPTIONS") {
    body = await req.text();
  }

  try {
    const upstream = await fetch(targetURL.toString(), {
      method: req.method,
      headers,
      body
    });

    const text = await upstream.text();
    return new Response(text, {
      status: upstream.status,
      headers: {
        "content-type": upstream.headers.get("content-type") || "application/json"
      }
    });
  } catch (err) {
    const msg = err instanceof Error ? err.message : "failed to reach backend";
    return Response.json(
      {
        error: `backend not reachable at ${backendBase}: ${msg}`
      },
      { status: 502 }
    );
  }
}

function resolveBackendBase() {
  const value =
    process.env.WORKTREE_BACKEND_BASE ||
    process.env.NEXT_PUBLIC_API_BASE ||
    DEFAULT_BACKEND;
  return value.endsWith("/") ? value.slice(0, -1) : value;
}
