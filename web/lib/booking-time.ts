function displayTimezone(timeZone: string) {
  try {
    return new Intl.DateTimeFormat("de-DE", { timeZone }).resolvedOptions()
      .timeZone
  } catch {
    return "Europe/Berlin"
  }
}

export function bookingDateInTimezone(date: Date, timeZone: string) {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: displayTimezone(timeZone),
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date)
}

export function formatBookingDateTime(startsAt: string, timeZone: string) {
  return new Intl.DateTimeFormat("de-DE", {
    dateStyle: "full",
    timeStyle: "short",
    timeZone: displayTimezone(timeZone),
  }).format(new Date(startsAt))
}
