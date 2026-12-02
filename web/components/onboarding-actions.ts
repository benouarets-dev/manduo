"use server"

import { revalidatePath } from "next/cache"

import { api } from "@/lib/api"
import { submit } from "@/lib/submit"

export type OnboardingStep = {
  id: string
  title: string
  description: string
  done: boolean
  href: string
}

export type OnboardingState = {
  dismissed: boolean
  completedCount: number
  totalCount: number
  percent: number
  steps: OnboardingStep[]
}

export async function dismissOnboarding() {
  const res = await submit({}, () =>
    api("/v1/onboarding/dismiss", {
      method: "POST",
      body: { dismiss: true },
    })
  )
  revalidatePath("/overview")
  return res
}
