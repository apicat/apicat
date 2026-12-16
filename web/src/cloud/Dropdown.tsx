import type { ComponentProps, ReactNode } from 'react'
import { DropdownMenu as Menu } from 'radix-ui'
import { cn } from '@/lib/utils'

export const menuItem =
  'flex cursor-pointer items-center gap-2.5 rounded-md px-3 py-2 text-sm outline-none data-[highlighted]:bg-hover'

export function Dropdown({
  trigger,
  className,
  ...props
}: ComponentProps<typeof Menu.Content> & { trigger: ReactNode }) {
  return (
    <Menu.Root>
      <Menu.Trigger asChild>{trigger}</Menu.Trigger>
      <Menu.Portal>
        <Menu.Content
          align="end"
          sideOffset={8}
          collisionPadding={12}
          className={cn(
            'z-50 min-w-40 max-w-[calc(100vw-2rem)] rounded-xl border bg-card p-1.5 shadow-lg',
            className,
          )}
          {...props}
        />
      </Menu.Portal>
    </Menu.Root>
  )
}
