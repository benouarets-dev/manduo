import { ActionForm } from "@/components/action-form"
import {
  setCustomerPaymentMethod,
  setCustomerSubscriptionPayment,
} from "@/components/customers/crm-actions"
import { CheckboxField, SelectField } from "@/components/field"
import { SettingsSection } from "@/components/settings-list"
import type { PaymentMethod } from "@/lib/api"

export function CustomerPaymentMethod({
  customerId,
  methodId,
  methods,
  readOnly,
  subscriptionSEPAAllowed,
  canSetSubscriptionPayment,
}: {
  customerId: string
  methodId: string | null
  methods: PaymentMethod[]
  readOnly: boolean
  subscriptionSEPAAllowed: boolean
  canSetSubscriptionPayment: boolean
}) {
  const current = methods.find((method) => method.id === methodId)

  return (
    <SettingsSection title="Zahlungsmethode">
      {readOnly ? (
        <p className="text-sm text-muted-foreground">
          {current?.name ?? "Keine Zahlungsmethode hinterlegt"}
        </p>
      ) : (
        <ActionForm
          key={methodId ?? "none"}
          action={setCustomerPaymentMethod.bind(null, customerId)}
          submit="Speichern"
          className="flex flex-wrap items-end gap-3"
          variant="outline"
        >
          <SelectField
            id="customer-payment-method"
            name="paymentMethodId"
            label="Bevorzugte Zahlungsmethode"
            className="max-w-xs"
            defaultValue={methodId ?? ""}
          >
            <option value="">Keine hinterlegt</option>
            {methods.map((method) => (
              <option key={method.id} value={method.id}>
                {method.name}
              </option>
            ))}
          </SelectField>
        </ActionForm>
      )}
      {canSetSubscriptionPayment ? (
        <ActionForm
          key={String(subscriptionSEPAAllowed)}
          action={setCustomerSubscriptionPayment.bind(null, customerId)}
          submit="Speichern"
          className="flex flex-wrap items-center gap-3"
          variant="outline"
        >
          <CheckboxField
            name="allowSepa"
            label="SEPA-Überweisung für Abonnements erlauben"
            defaultChecked={subscriptionSEPAAllowed}
          />
        </ActionForm>
      ) : (
        <p className="text-sm text-muted-foreground">
          {subscriptionSEPAAllowed
            ? "Abonnements: online oder per SEPA-Überweisung."
            : "Abonnements: ausschließlich online."}
        </p>
      )}
    </SettingsSection>
  )
}
