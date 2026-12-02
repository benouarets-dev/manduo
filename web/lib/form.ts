export type FormState = {
  ok?: boolean
  error?: string
  errors?: Record<string, string>
  /** Wird genau einmal angezeigt, zum Beispiel ein Einladungslink. */
  secret?: string
  values?: Record<string, string>
}
