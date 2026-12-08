"use client";

import { createContext, useContext, type ReactNode } from "react";

export interface ProjectAccess {
  canWrite: boolean;
  canManage: boolean;
}

const ProjectAccessContext = createContext<ProjectAccess | null>(null);

/** What the caller may do in this folder, as the API decided it. */
export function ProjectAccessProvider({
  access,
  children,
}: {
  access: ProjectAccess;
  children: ReactNode;
}) {
  return (
    <ProjectAccessContext.Provider value={access}>
      {children}
    </ProjectAccessContext.Provider>
  );
}

export function useProjectAccess(): ProjectAccess {
  const access = useContext(ProjectAccessContext);
  if (!access) {
    throw new Error(
      "useProjectAccess must be used within ProjectAccessProvider"
    );
  }
  return access;
}
