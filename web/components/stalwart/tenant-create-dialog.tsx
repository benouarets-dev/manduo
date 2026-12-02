import { CreateDialog } from "@/components/create-dialog"
import { TextField } from "@/components/field"
import { createStalwartTenant } from "@/components/stalwart/actions"

export function TenantCreateDialog() {
  return (
    <CreateDialog
      trigger="Tenant anlegen"
      title="Tenant anlegen"
      description="Legt einen Tenant auf dem verbundenen Stalwart-Server an."
      action={createStalwartTenant}
      submit="Anlegen"
      sections={[
        {
          value: "tenant",
          label: "Tenant-Daten",
          content: (
            <TextField name="name" label="Name" pattern=".*\S.*" required />
          ),
        },
        {
          value: "storage",
          label: "Speicherlimit",
          content: (
            <p className="text-sm text-muted-foreground">
              Manduo leitet das Speicherlimit beim vollständigen Abgleich aus
              den aktiven Postfächern der zugeordneten Domains ab.
            </p>
          ),
        },
      ]}
    />
  )
}
