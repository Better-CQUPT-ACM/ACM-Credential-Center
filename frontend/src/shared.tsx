import { useRef, useState, type ReactNode } from 'react'
import { Dialog, DialogContent, DialogTitle, DialogHeader } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { explain, type AdminApi } from './api'
import type { Contest } from './roster'
import { cn } from '@/lib/utils'

export type PanelProps = {
  api: AdminApi
  contest: Contest
  close: () => void
  complete: (message: string) => void
}

export function keys<T extends object>(obj: T) {
  return Object.keys(obj) as (keyof T & string)[]
}

export function useTask() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const running = useRef(false)
  async function run(task: () => Promise<void>, report = explain) {
    if (running.current) return
    running.current = true
    setBusy(true)
    setError('')
    try {
      await task()
    } catch (e) {
      setError(report(e))
    } finally {
      running.current = false
      setBusy(false)
    }
  }
  return { busy, error, setError, run }
}

export function Feedback({ error, notice }: { error?: string; notice?: string }) {
  return (
    <>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className="text-emerald-700 dark:text-emerald-400">
          {notice}
        </p>
      )}
    </>
  )
}

export function Status({ children, good, bad }: { children: ReactNode; good?: boolean; bad?: boolean }) {
  return (
    <Badge
      variant="secondary"
      className={cn(
        'font-normal',
        good && 'bg-emerald-50 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300',
        bad && 'text-destructive bg-destructive/10',
      )}
    >
      {children}
    </Badge>
  )
}

export function Modal({
  title,
  busy,
  close,
  children,
  className,
}: {
  title: string
  busy: boolean
  close: () => void
  children: ReactNode
  className?: string
}) {
  return (
    <Dialog
      open
      onOpenChange={(value) => {
        if (!value && !busy) close()
      }}
    >
      <DialogContent
        className={cn(
          'max-h-[90dvh] overflow-y-auto overflow-x-hidden p-5 sm:max-w-lg [grid-template-columns:minmax(0,1fr)]',
          className,
        )}
        aria-describedby={undefined}
        onPointerDownOutside={(e) => e.preventDefault()}
        showCloseButton={!busy}
      >
        <DialogHeader className="pr-7 text-left">
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}

export function Actions({
  busy,
  close,
  children,
  disabled,
  danger,
  onConfirm,
  cancel = '取消',
}: {
  busy: boolean
  close: () => void
  children: ReactNode
  disabled?: boolean
  danger?: boolean
  onConfirm?: () => void
  cancel?: string
}) {
  return (
    <div className="row end pt-1">
      <Button type="button" variant="outline" disabled={busy} onClick={close}>
        {cancel}
      </Button>
      <Button
        type={onConfirm ? 'button' : 'submit'}
        disabled={busy || disabled}
        variant={danger ? 'destructive' : 'default'}
        onClick={onConfirm}
      >
        {busy ? '处理中…' : children}
      </Button>
    </div>
  )
}
