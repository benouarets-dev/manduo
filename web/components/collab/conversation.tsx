import { ArrowDownIcon } from "lucide-react"

import { ConversationComposer } from "./conversation-composer"
import { ConversationLive } from "./conversation-live"
import { AutoRefresh } from "@/components/auto-refresh"
import { Pager } from "@/components/pager"
import { Badge } from "@/components/ui/badge"
import { Bubble, BubbleContent } from "@/components/ui/bubble"
import {
  Message,
  MessageAvatar,
  MessageContent,
  MessageFooter,
  MessageGroup,
  MessageHeader,
} from "@/components/ui/message"
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller"
import { UserAvatar } from "@/components/user-avatar"
import type { MessagePage } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import type { FormState } from "@/lib/form"
import { berlinParts } from "@/lib/time"
import { cn } from "@/lib/utils"

export function Conversation({
  messages,
  page,
  pageParam,
  staff,
  action,
  realtime,
  className,
}: {
  messages: MessagePage
  page: number
  pageParam?: string
  staff: boolean
  action?: (state: FormState, form: FormData) => Promise<FormState>
  realtime?: { scope: "ticket" | "project"; id: string }
  className?: string
}) {
  const groups = messageGroups(messages.items)
  const canReply = Boolean(action && page === 1)
  const latestMessageId = page === 1 ? messages.items[0]?.id : undefined
  const latestOwnMessageId =
    page === 1 ? messages.items.find((m) => m.own)?.id : undefined
  return (
    <section
      aria-label="Unterhaltung"
      className={cn(
        "flex min-w-0 flex-col overflow-hidden rounded-2xl border bg-card",
        // Leer wächst die Unterhaltung nur so hoch wie Hinweis und Eingabe.
        messages.total > 0 && "h-[calc(100dvh-14.5rem)] min-h-[26rem]",
        className
      )}
    >
      {realtime ? (
        <ConversationLive
          scope={realtime.scope}
          scopeId={realtime.id}
          staff={staff}
          latestMessageId={latestMessageId}
          latestOwnMessageId={latestOwnMessageId}
        />
      ) : (
        <AutoRefresh seconds={10} />
      )}
      {messages.total > 0 ? (
        <MessageScrollerProvider autoScroll defaultScrollPosition="end">
          <MessageScroller className="min-h-0 flex-1">
            <MessageScrollerViewport
              aria-label="Nachrichten"
              className="flex flex-1 flex-col"
            >
              <MessageScrollerContent
                className={cn(
                  "mt-auto h-auto min-h-0 shrink-0 gap-5 px-4 pt-5 sm:px-6",
                  canReply ? "pb-3" : "pb-5"
                )}
              >
                <Pager total={messages.total} param={pageParam} />
                {groups.map(({ date, showDate, items }) => (
                  <MessageScrollerItem
                    key={items[0].id}
                    messageId={items[0].id}
                  >
                    {showDate && (
                      <div className="mb-5 flex justify-center text-xs text-muted-foreground">
                        <time dateTime={date}>{formatDate(date)}</time>
                      </div>
                    )}
                    <MessageGroup className="gap-1">
                      {items.map((message, index) => (
                        <Message
                          key={message.id}
                          align={message.own ? "end" : "start"}
                        >
                          <MessageAvatar className="bg-transparent group-has-data-[slot=message-footer]/message:-translate-y-5">
                            {index === items.length - 1 && (
                              <UserAvatar
                                name={message.author}
                                email={message.author}
                              />
                            )}
                          </MessageAvatar>
                          <MessageContent className="gap-1">
                            {index === 0 && (
                              <MessageHeader className="flex-wrap gap-x-2">
                                <span className="font-medium text-foreground">
                                  {message.own ? "Du" : message.author}
                                </span>
                                {message.internal && (
                                  <Badge variant="warning">Intern</Badge>
                                )}
                              </MessageHeader>
                            )}
                            <Bubble
                              variant={
                                message.internal
                                  ? "outline"
                                  : message.own
                                    ? "tinted"
                                    : "secondary"
                              }
                              className={
                                message.internal
                                  ? "*:data-[slot=bubble-content]:border-warning! *:data-[slot=bubble-content]:bg-warning-tint!"
                                  : undefined
                              }
                            >
                              <BubbleContent
                                className={
                                  message.internal
                                    ? "border-dashed wrap-anywhere whitespace-pre-wrap"
                                    : "wrap-anywhere whitespace-pre-wrap"
                                }
                              >
                                {message.body}
                              </BubbleContent>
                            </Bubble>
                            <MessageFooter>
                              <time dateTime={message.createdAt}>
                                {berlinParts(message.createdAt).time.slice(
                                  0,
                                  5
                                )}
                              </time>
                            </MessageFooter>
                          </MessageContent>
                        </Message>
                      ))}
                    </MessageGroup>
                  </MessageScrollerItem>
                ))}
              </MessageScrollerContent>
            </MessageScrollerViewport>
            <MessageScrollerButton>
              <ArrowDownIcon aria-hidden />
              <span className="sr-only">Nach unten scrollen</span>
            </MessageScrollerButton>
          </MessageScroller>
        </MessageScrollerProvider>
      ) : (
        <div className="flex flex-1 items-center justify-center px-4 py-10 sm:px-6">
          <p className="text-center text-sm text-muted-foreground">
            Hier gibt es noch keine Nachrichten.
          </p>
        </div>
      )}
      {canReply && action && (
        <ConversationComposer action={action} staff={staff} />
      )}
    </section>
  )
}

type Entry = MessagePage["items"][number]
type Group = { date: string; showDate: boolean; items: Entry[] }

function messageGroups(items: Entry[]) {
  const groups: Group[] = []
  for (const entry of items.toReversed()) {
    const { date } = berlinParts(entry.createdAt)
    const group = groups.at(-1)
    const sender = group?.items[0]
    if (
      group?.date === date &&
      sender?.author === entry.author &&
      sender.side === entry.side &&
      sender.own === entry.own &&
      sender.internal === entry.internal
    ) {
      group.items.push(entry)
    } else {
      groups.push({ date, showDate: group?.date !== date, items: [entry] })
    }
  }
  return groups
}
