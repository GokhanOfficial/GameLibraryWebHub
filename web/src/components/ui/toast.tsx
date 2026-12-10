import { AlertTriangle, Check, X } from 'lucide-react'
import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

type Kind = 'success' | 'error' | 'info'
type ToastAction = { label: string; run: () => void }
type ToastItem = { id: number; kind: Kind; message: string; action?: ToastAction }
type Push = (message: string, kind?: Kind, action?: ToastAction) => void

const ToastContext = createContext<Push>(() => undefined)

/**
 * Brief status messages. Errors use role="alert"; the rest are polite status updates.
 * A toast with an action stays until it is used or dismissed.
 */
export function ToastProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  const [items, setItems] = useState<ToastItem[]>([])
  const nextId = useRef(1)

  const dismiss = useCallback((id: number) => setItems((prev) => prev.filter((x) => x.id !== id)), [])
  const push = useCallback<Push>(
    (message, kind = 'success', action) => {
      const id = nextId.current++
      // Repeating an actionable toast replaces it instead of stacking.
      setItems((prev) => [
        ...prev.filter((x) => !action || x.message !== message).slice(-3),
        { id, kind, message, action },
      ])
      if (!action) window.setTimeout(() => dismiss(id), kind === 'error' ? 9000 : 5500)
    },
    [dismiss],
  )
  const value = useMemo(() => push, [push])

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="toasts" aria-live="polite">
        {items.map((item) => (
          <div key={item.id} className={`toast ${item.kind}`} role={item.kind === 'error' ? 'alert' : 'status'}>
            <span className="ti" aria-hidden="true">
              {item.kind === 'error' ? <AlertTriangle size={16} strokeWidth={2.2} /> : <Check size={16} strokeWidth={2.6} />}
            </span>
            <span className="tm">{item.message}</span>
            {item.action && (
              <button
                type="button"
                className="ta"
                onClick={() => {
                  dismiss(item.id)
                  item.action?.run()
                }}
              >
                {item.action.label}
              </button>
            )}
            <button type="button" className="tx" aria-label={t('common.dismiss')} onClick={() => dismiss(item.id)}>
              <X size={14} strokeWidth={2.4} aria-hidden="true" />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

export const useToast = () => useContext(ToastContext)
