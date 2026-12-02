export const smallBusinessTaxNote = "Umsatzsteuer nicht erhoben gemäß §19UStG."

export function priceTaxNote(taxRegime: string, taxCents: number) {
  if (taxRegime === "small_business") return smallBusinessTaxNote
  if (taxCents !== 0) return "inkl. USt."
  return undefined
}
