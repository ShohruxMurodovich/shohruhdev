"use client";

import * as React from "react";

import { getResource } from "./resources";
import { useAccount } from "./session-provider";
import { ResourceForm } from "./ui/resource-form";
import { ResourceTable, type Row } from "./ui/resource-table";

/**
 * One admin resource screen: list, create, edit.
 *
 * The route file renders `<ResourceScreen resourceKey="projects" />` — a STRING,
 * because a resource config holds zod schemas, icon components and predicate
 * functions, none of which survive the RSC boundary. Resolving the key here, in a
 * client module, is what keeps the config whole.
 */
export function ResourceScreen({ resourceKey }: { resourceKey: string }) {
  const resource = React.useMemo(() => getResource(resourceKey), [resourceKey]);
  const { can, hasRole } = useAccount();

  /*
   The list and the form are one screen with two modes, not two routes.

   A separate /admin/projects/[id]/edit route would re-fetch the list on every
   cancel and lose the filter and page the editor was on. Keeping both here means
   "back" returns to exactly the list they left.
  */
  const [editing, setEditing] = React.useState<Row | null | undefined>(undefined);
  const [reloadKey, setReloadKey] = React.useState(0);

  const mayRead = resource.role
    ? hasRole(resource.role)
    : !resource.readPermission || can(resource.readPermission);

  if (!mayRead) {
    /*
     A refusal, not a redirect.

     The API refuses these requests too — this is the courtesy version, so an
     editor who follows a bookmark to /admin/users gets a sentence instead of a
     screen full of 403s. It is not access control: hiding a screen is not the
     same as protecting it, and the API is what protects it.
    */
    return (
      <div className="mx-auto max-w-lg py-16 text-center">
        <h1 className="text-lg font-semibold text-foreground">Not available to your role</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          {resource.plural} are restricted. Ask an administrator if you need access.
        </p>
      </div>
    );
  }

  if (editing !== undefined) {
    return (
      <ResourceForm
        resource={resource}
        record={editing}
        onDone={() => {
          setEditing(undefined);
          // Bumping the key remounts the table, which reloads it. Cheaper to
          // reason about than threading a refresh callback through the tree, and
          // the list is small enough that a remount is imperceptible.
          setReloadKey((n) => n + 1);
        }}
        onCancel={() => setEditing(undefined)}
      />
    );
  }

  return (
    <ResourceTable
      key={reloadKey}
      resource={resource}
      onEdit={(row) => setEditing(row)}
      onCreate={() => setEditing(null)}
    />
  );
}
