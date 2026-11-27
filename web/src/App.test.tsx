import { render, screen } from '@testing-library/react'
import App from './App'

describe('App', () => {
  it('renders the product name and value proposition', () => {
    render(<App />)

    expect(screen.getByRole('heading', { name: 'DockUp' })).toBeInTheDocument()
    expect(screen.getByText(/roll back automatically/i)).toBeInTheDocument()
  })
})
