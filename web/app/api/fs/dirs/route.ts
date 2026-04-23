import { promises as fs } from "fs";
import os from "os";
import path from "path";
import { NextRequest } from "next/server";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

type DirectoryEntry = {
  name: string;
  path: string;
};

export async function GET(req: NextRequest) {
  const requestedPath = req.nextUrl.searchParams.get("path");
  const showHidden = req.nextUrl.searchParams.get("show_hidden") === "true";
  const homePath = path.resolve(os.homedir());
  const allowedRoots = resolveAllowedRoots(homePath);
  const targetPath = path.resolve(requestedPath?.trim() || homePath);

  if (!isAllowedPath(targetPath, allowedRoots)) {
    return Response.json(
      {
        error: `path is outside configured browser roots: ${allowedRoots.join(", ")}`
      },
      { status: 403 }
    );
  }

  try {
    const stat = await fs.stat(targetPath);
    if (!stat.isDirectory()) {
      return Response.json({ error: `${targetPath} is not a directory` }, { status: 400 });
    }

    const entries = await readDirectoryEntries(targetPath, showHidden);
    const parentPath = parentWithinRoots(targetPath, allowedRoots);

    return Response.json({
      path: targetPath,
      parent_path: parentPath,
      home_path: homePath,
      allowed_roots: allowedRoots,
      entries
    });
  } catch (err) {
    const message = err instanceof Error ? err.message : "failed to read directory";
    return Response.json({ error: message }, { status: 500 });
  }
}

function resolveAllowedRoots(homePath: string) {
  const configuredRoots =
    process.env.WORKTREE_PATH_BROWSER_ROOTS?.split(path.delimiter)
      .map((root) => root.trim())
      .filter(Boolean) || [];

  const roots = configuredRoots.length > 0 ? configuredRoots : [homePath];
  return Array.from(new Set(roots.map((root) => path.resolve(root))));
}

function isAllowedPath(targetPath: string, allowedRoots: string[]) {
  return allowedRoots.some((root) => isPathInside(targetPath, root));
}

function isPathInside(targetPath: string, root: string) {
  const relative = path.relative(root, targetPath);
  return relative === "" || (!!relative && !relative.startsWith("..") && !path.isAbsolute(relative));
}

function parentWithinRoots(targetPath: string, allowedRoots: string[]) {
  const parentPath = path.dirname(targetPath);
  if (parentPath === targetPath) {
    return null;
  }
  return isAllowedPath(parentPath, allowedRoots) ? parentPath : null;
}

async function readDirectoryEntries(targetPath: string, showHidden: boolean) {
  const dirents = await fs.readdir(targetPath, { withFileTypes: true });
  const entries = await Promise.all(
    dirents.map(async (dirent): Promise<DirectoryEntry | null> => {
      if (!showHidden && dirent.name.startsWith(".")) {
        return null;
      }

      const entryPath = path.join(targetPath, dirent.name);

      if (dirent.isDirectory()) {
        return { name: dirent.name, path: entryPath };
      }

      if (!dirent.isSymbolicLink()) {
        return null;
      }

      try {
        const stat = await fs.stat(entryPath);
        return stat.isDirectory() ? { name: dirent.name, path: entryPath } : null;
      } catch {
        return null;
      }
    })
  );

  return entries
    .filter((entry): entry is DirectoryEntry => Boolean(entry))
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
}
