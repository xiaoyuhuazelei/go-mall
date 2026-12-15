/**
 * 结算页收货信息草稿。
 * 只写入 sessionStorage，用于当前标签页内填写/刷新回填；不作为用户地址簿，也不会随注销同步到服务端。
 */
export interface CheckoutDraft {
  receiver_name: string
  receiver_phone: string
  receiver_address: string
}

const DRAFT_KEY = 'mall_web_checkout_draft'

export function emptyCheckoutDraft(): CheckoutDraft {
  return {
    receiver_name: '',
    receiver_phone: '',
    receiver_address: '',
  }
}

export function loadCheckoutDraft(): CheckoutDraft {
  try {
    const raw = sessionStorage.getItem(DRAFT_KEY)
    if (!raw) return emptyCheckoutDraft()
    const parsed = JSON.parse(raw) as Partial<CheckoutDraft>
    return {
      receiver_name: typeof parsed.receiver_name === 'string' ? parsed.receiver_name : '',
      receiver_phone: typeof parsed.receiver_phone === 'string' ? parsed.receiver_phone : '',
      receiver_address: typeof parsed.receiver_address === 'string' ? parsed.receiver_address : '',
    }
  } catch {
    return emptyCheckoutDraft()
  }
}

export function saveCheckoutDraft(draft: CheckoutDraft): void {
  try {
    sessionStorage.setItem(
      DRAFT_KEY,
      JSON.stringify({
        receiver_name: draft.receiver_name,
        receiver_phone: draft.receiver_phone,
        receiver_address: draft.receiver_address,
      }),
    )
  } catch {
    // sessionStorage 不可用时不影响下单。
  }
}
