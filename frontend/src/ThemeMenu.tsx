import { useEffect, useState } from 'react'
import { Moon, Sun } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from '@/components/ui/dropdown-menu'

const choices = { system: '跟随系统', light: '浅色模式', dark: '深色模式' }

export default function ThemeMenu() {
  const [theme, setTheme] = useState(() => {
    try {
      const saved = localStorage.getItem('acm.theme')
      if (saved === 'light' || saved === 'dark') return saved
    } catch {
      /* 浏览器可禁用存储 */
    }
    return 'system'
  })
  useEffect(() => {
    const media = matchMedia('(prefers-color-scheme: dark)')
    const apply = () =>
      document.documentElement.classList.toggle('dark', theme === 'dark' || (theme === 'system' && media.matches))
    apply()
    media.addEventListener('change', apply)
    try {
      localStorage.setItem('acm.theme', theme)
    } catch {
      /* 仍可在本页切换 */
    }
    return () => media.removeEventListener('change', apply)
  }, [theme])
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="icon" className="icon-btn" aria-label="切换主题" title="切换主题">
          <Sun className="dark:hidden" />
          <Moon className="hidden dark:block" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup value={theme} onValueChange={setTheme}>
          {Object.entries(choices).map(([key, label]) => (
            <DropdownMenuRadioItem key={key} value={key}>
              {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
