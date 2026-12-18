/** Sternchen für Pflichtfelder; Screenreader hören „Pflichtfeld“ statt „Stern“. */
export function RequiredMark({
  className = "text-destructive",
}: {
  className?: string
}) {
  return (
    <>
      <span aria-hidden className={className}>
        {" "}
        *
      </span>
      <span className="sr-only"> (Pflichtfeld)</span>
    </>
  )
}
