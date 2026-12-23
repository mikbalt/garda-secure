import { useEffect, useRef } from 'react'

// BarcodeDetector is in Chrome on Android (D-196); TypeScript's DOM lib lacks it.
interface Detector {
  detect(source: HTMLVideoElement): Promise<{ rawValue: string }[]>
}
declare global {
  interface Window {
    BarcodeDetector?: new (opts: { formats: string[] }) => Detector
  }
}

/**
 * Rear camera with BarcodeDetector; calls onResult once with the first QR
 * text. Without BarcodeDetector or a camera it calls onUnsupported.
 */
export function QrScanner({ onResult, onUnsupported }: { onResult: (text: string) => void; onUnsupported: () => void }) {
  const video = useRef<HTMLVideoElement>(null)
  const done = useRef(onResult)
  const fail = useRef(onUnsupported)
  useEffect(() => {
    done.current = onResult
    fail.current = onUnsupported
  })

  useEffect(() => {
    let stream: MediaStream | null = null
    let timer = 0
    let stopped = false
    const Ctor = window.BarcodeDetector
    if (!Ctor || !navigator.mediaDevices?.getUserMedia) {
      fail.current()
      return
    }
    const detector = new Ctor({ formats: ['qr_code'] })
    navigator.mediaDevices
      .getUserMedia({ video: { facingMode: 'environment' }, audio: false })
      .then(async (s) => {
        stream = s
        if (stopped || !video.current) return
        video.current.srcObject = s
        await video.current.play()
        const tick = async () => {
          if (stopped || !video.current) return
          const codes = await detector.detect(video.current).catch(() => [])
          if (codes[0]?.rawValue) {
            stopped = true
            done.current(codes[0].rawValue)
            return
          }
          timer = window.setTimeout(tick, 250)
        }
        void tick()
      })
      .catch(() => fail.current())
    return () => {
      stopped = true
      window.clearTimeout(timer)
      stream?.getTracks().forEach((tr) => tr.stop())
    }
  }, [])

  return <video ref={video} className="aspect-square w-full rounded-xl bg-black object-cover" muted playsInline />
}
