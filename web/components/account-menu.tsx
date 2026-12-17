"use client"

import * as React from "react"
import { ChevronsUpDownIcon, LogOutIcon, UserPenIcon } from "lucide-react"

import { type Profile, ProfileDialog } from "@/components/profile-dialog"
import { type Sandbox, useSandboxMenu } from "@/components/sandbox-switch"
import { Badge } from "@/components/ui/badge"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { UserAvatar } from "@/components/user-avatar"

export type Account = {
  name: string
  email: string
  role?: string
}

export function AccountMenu({
  account,
  canSignOut,
  trigger,
  sandbox,
  profile,
}: {
  account: Account
  canSignOut: boolean
  trigger: React.ReactElement
  /** Nur in der Verwaltung: Testbereich statt echter Daten. */
  sandbox?: Sandbox
  /** Nur in der Verwaltung: eigene Angaben bearbeiten. */
  profile?: Profile
}) {
  const [profileOpen, setProfileOpen] = React.useState(false)
  const signOut = React.useRef<HTMLFormElement>(null)
  const { name, email, role } = account
  const sandboxMenu = useSandboxMenu(
    sandbox ?? { active: false, canReset: false }
  )

  return (
    <>
      <DropdownMenu>
        {canSignOut && (
          <form ref={signOut} action="/auth/sign-out" method="post" hidden />
        )}
        <DropdownMenuTrigger
          render={trigger}
          aria-label={`Kontomenü für ${name}`}
        >
          <span className="relative shrink-0">
            <UserAvatar name={name} email={email || name} />
            {sandbox?.active && (
              <span
                aria-label="Testmodus aktiv"
                className="absolute -top-0.5 -right-0.5 size-2.5 rounded-full bg-muted-foreground ring-2 ring-sidebar"
              />
            )}
          </span>
          <div className="grid min-w-0 flex-1 text-left text-sm leading-tight">
            <span className="truncate font-medium">{name}</span>
            {email && email !== name && (
              <span className="truncate text-xs text-muted-foreground">
                {email}
              </span>
            )}
          </div>
          <ChevronsUpDownIcon aria-hidden className="ml-auto size-4 shrink-0" />
        </DropdownMenuTrigger>
        <DropdownMenuContent className="min-w-60" align="end" side="top">
          <DropdownMenuGroup>
            <DropdownMenuLabel className="grid gap-1 px-2 py-2">
              <span className="truncate text-sm font-medium text-foreground">
                {name}
              </span>
              {email && email !== name && (
                <span className="truncate">{email}</span>
              )}
              {role && (
                <Badge variant="secondary" className="mt-1">
                  {role}
                </Badge>
              )}
            </DropdownMenuLabel>
            {profile && (
              <DropdownMenuItem onClick={() => setProfileOpen(true)}>
                <UserPenIcon aria-hidden />
                Profil bearbeiten
              </DropdownMenuItem>
            )}
          </DropdownMenuGroup>
          {sandbox && sandboxMenu.items}
          <DropdownMenuGroup>
            {canSignOut && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  onClick={() => signOut.current?.requestSubmit()}
                >
                  <LogOutIcon aria-hidden />
                  Abmelden
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      {sandbox && sandboxMenu.dialog}
      {profile && (
        <ProfileDialog
          profile={profile}
          open={profileOpen}
          onOpenChange={setProfileOpen}
        />
      )}
    </>
  )
}
