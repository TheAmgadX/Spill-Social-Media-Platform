import { useEffect, useRef, useState } from 'react'

interface Particle {
  x: number
  y: number
  vx: number
  vy: number
  size: number
  alpha: number
  decay: number
  color: string
}

const PALETTE = ['#ff5c8a', '#6b5ce7', '#2ec4b6', '#ffbe0b', '#fb5607', '#8ac926', '#3a86ff']

function spawn(list: Particle[], x: number, y: number, count: number): void {
  for (let i = 0; i < count; i += 1) {
    const angle = (Math.PI * 2 * i) / count + (Math.random() - 0.5) * 0.25
    const speed = 1.8 + Math.random() * 4.2
    list.push({
      x,
      y,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      size: 2 + Math.random() * 2.4,
      alpha: 1,
      decay: 0.01 + Math.random() * 0.012,
      color: PALETTE[Math.floor(Math.random() * PALETTE.length)],
    })
  }
}

/*
 * The About Us fireworks: the page dims for a moment with a burst of colour,
 * then smaller fireworks keep popping on both sides while the About Us panel is open.
 * Changing `replayKey` plays the opening show again.
 */
export function FireworksLayer({ replayKey }: { replayKey: number }) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const [intro, setIntro] = useState(true)

  useEffect(() => {
    const reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
    const canvas = canvasRef.current
    const context = canvas?.getContext('2d')
    if (reduced || !canvas || !context) {
      setIntro(false)
      return undefined
    }

    setIntro(true)
    const particles: Particle[] = []
    const resize = () => {
      canvas.width = window.innerWidth
      canvas.height = window.innerHeight
    }
    resize()
    window.addEventListener('resize', resize)

    const timers = [0, 250, 500, 800, 1100, 1400, 1700].map((delay) =>
      window.setTimeout(() => spawn(particles, canvas.width * (0.15 + Math.random() * 0.7), canvas.height * (0.15 + Math.random() * 0.45), 40), delay),
    )
    const endIntro = window.setTimeout(() => setIntro(false), 2300)
    const sides = window.setInterval(() => {
      spawn(particles, canvas.width * 0.07, canvas.height * (0.3 + Math.random() * 0.4), 22)
      spawn(particles, canvas.width * 0.93, canvas.height * (0.3 + Math.random() * 0.4), 22)
    }, 1500)

    let frame = 0
    const loop = () => {
      context.clearRect(0, 0, canvas.width, canvas.height)
      for (let i = particles.length - 1; i >= 0; i -= 1) {
        const particle = particles[i]
        particle.x += particle.vx
        particle.y += particle.vy
        particle.vy += 0.06
        particle.vx *= 0.985
        particle.alpha -= particle.decay
        if (particle.alpha <= 0) {
          particles.splice(i, 1)
          continue
        }
        context.globalAlpha = particle.alpha
        context.fillStyle = particle.color
        context.beginPath()
        context.arc(particle.x, particle.y, particle.size, 0, Math.PI * 2)
        context.fill()
      }
      context.globalAlpha = 1
      frame = window.requestAnimationFrame(loop)
    }
    frame = window.requestAnimationFrame(loop)

    return () => {
      window.cancelAnimationFrame(frame)
      window.removeEventListener('resize', resize)
      window.clearInterval(sides)
      window.clearTimeout(endIntro)
      timers.forEach((timer) => window.clearTimeout(timer))
    }
  }, [replayKey])

  return (
    <>
      <div className={`about-dim-overlay ${intro ? 'active' : ''}`} aria-hidden="true" />
      <canvas ref={canvasRef} className={`fireworks-canvas ${intro ? '' : 'side'}`} aria-hidden="true" />
    </>
  )
}
