import { BrowserRouter } from 'react-router-dom'

import { AuthProvider } from './app/AuthProvider'
import { AppRoutes } from './app/AppRoutes'
import { ThemeProvider } from './app/ThemeProvider'
import { ToastProvider } from './app/ToastProvider'

export default function App() {
  return (
    <ThemeProvider>
      <BrowserRouter>
        <ToastProvider>
          <AuthProvider>
            <AppRoutes />
          </AuthProvider>
        </ToastProvider>
      </BrowserRouter>
    </ThemeProvider>
  )
}
