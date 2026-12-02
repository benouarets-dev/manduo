type AppleMailProfile = {
  id: string
  email: string
  displayName: string
  imapHost: string
  smtpHost: string
}

function escapeXml(value: string) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&apos;")
}

export function appleMailProfile(mailbox: AppleMailProfile) {
  const identifier = escapeXml(`app.manduo.mail.${mailbox.id}`)
  const email = escapeXml(mailbox.email)
  const name = escapeXml(mailbox.displayName || mailbox.email)
  const imapHost = escapeXml(mailbox.imapHost)
  const smtpHost = escapeXml(mailbox.smtpHost)

  return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
  <dict>
    <key>PayloadType</key><string>Configuration</string>
    <key>PayloadVersion</key><integer>1</integer>
    <key>PayloadIdentifier</key><string>${identifier}</string>
    <key>PayloadUUID</key><string>${crypto.randomUUID()}</string>
    <key>PayloadDisplayName</key><string>${email}</string>
    <key>PayloadContent</key>
    <array>
      <dict>
        <key>PayloadType</key><string>com.apple.mail.managed</string>
        <key>PayloadVersion</key><integer>1</integer>
        <key>PayloadIdentifier</key><string>${identifier}.account</string>
        <key>PayloadUUID</key><string>${crypto.randomUUID()}</string>
        <key>PayloadDisplayName</key><string>Apple Mail</string>
        <key>EmailAccountType</key><string>EmailTypeIMAP</string>
        <key>EmailAccountDescription</key><string>${email}</string>
        <key>EmailAccountName</key><string>${name}</string>
        <key>EmailAddress</key><string>${email}</string>
        <key>IncomingMailServerAuthentication</key><string>EmailAuthPassword</string>
        <key>IncomingMailServerHostName</key><string>${imapHost}</string>
        <key>IncomingMailServerPortNumber</key><integer>993</integer>
        <key>IncomingMailServerUseSSL</key><true/>
        <key>IncomingMailServerUsername</key><string>${email}</string>
        <key>OutgoingMailServerAuthentication</key><string>EmailAuthPassword</string>
        <key>OutgoingMailServerHostName</key><string>${smtpHost}</string>
        <key>OutgoingMailServerPortNumber</key><integer>465</integer>
        <key>OutgoingMailServerUseSSL</key><true/>
        <key>OutgoingMailServerUsername</key><string>${email}</string>
        <key>OutgoingPasswordSameAsIncomingPassword</key><true/>
      </dict>
    </array>
  </dict>
</plist>
`
}
