"use client"

import * as React from "react"

import { roles } from "./roles"
import { useFormState } from "@/components/action-form"
import { OptionSelect } from "@/components/option-select"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import type { Contact } from "@/lib/api"

/** Rolle und daneben die Freigabeberechtigung, die Admins immer haben. */
export function RoleFields({
  contact,
  ownAccess,
}: {
  contact?: Contact
  ownAccess?: boolean
}) {
  const { errors } = useFormState()
  const roleId = React.useId()
  const approverId = React.useId()
  const descriptionId = React.useId()
  const [role, setRole] = React.useState<string>(contact?.role ?? "employee")
  const [approver, setApprover] = React.useState(
    contact !== undefined && contact.role !== "admin" && contact.approver
  )
  const admin = role === "admin"
  const checked = admin || approver
  return (
    <div className="grid items-start gap-4 sm:grid-cols-2">
      <Field data-invalid={!!errors?.role}>
        <FieldLabel htmlFor={roleId}>Rolle im Portal</FieldLabel>
        <OptionSelect
          id={roleId}
          name="role"
          value={role}
          disabled={ownAccess}
          onValueChange={(value) => setRole(value)}
        >
          {Object.entries(roles).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </OptionSelect>
        {ownAccess && <input type="hidden" name="role" value={role} />}
        <FieldDescription>
          {ownAccess
            ? "Deine eigene Rolle ist hier fest vorgegeben."
            : "Admins verwalten die Zugänge ihrer Kollegen."}
        </FieldDescription>
        {errors?.role && <FieldError>{errors.role}</FieldError>}
      </Field>
      <Field orientation="horizontal" className="sm:pt-8">
        <Switch
          id={approverId}
          aria-describedby={descriptionId}
          checked={checked}
          disabled={admin || ownAccess}
          onCheckedChange={setApprover}
        />
        <input type="hidden" name="approver" value={String(checked)} />
        <FieldContent>
          <FieldLabel htmlFor={approverId} className="font-normal">
            Freigabeberechtigt
          </FieldLabel>
          <FieldDescription id={descriptionId}>
            {admin
              ? "Admins dürfen immer freigeben."
              : "Darf Angebote freigeben, unabhängig von der Rolle."}
          </FieldDescription>
        </FieldContent>
      </Field>
    </div>
  )
}
