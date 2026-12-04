import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function documentPath(projectId?: string, revision?: string) {
  if (!projectId) return ''
  return '/projects/' + projectId + (revision ? '/revisions/' + encodeURIComponent(revision) : '')
}
