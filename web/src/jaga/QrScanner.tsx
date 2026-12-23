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
 * The bundled WASM decoder (zxing-wasm) for browsers without
 * BarcodeDetector, loaded only then. The .wasm comes from our own
 * /assets/, never the package's default CDN.
 */
async function wasmDetector(): Promise<Detector> {
  const [{ prepareZXingModule, readBarcodes }, { default: wasmUrl }] = await Promise.all([
    import('zxing-wasm/reader'),
    import('zxing-wasm/reader/zxing_reader.wasm?url'),
  ])
  prepareZXingModule({ overrides: { locateFile: (file: string, prefix: string) => (file.endsWith('.wasm') ? wasmUrl : prefix + file) } })
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  return {
    async detect(v) {
      if (!ctx || !v.videoWidth) return []
      canvas.width = v.videoWidth
      canvas.height = v.videoHeight
      ctx.drawImage(v, 0, 0)
      const found = await readBarcodes(ctx.getImageData(0, 0, canvas.width, canvas.height), { formats: ['QRCode'], maxNumberOfSymbols: 1 })
      return found.filter((r) => r.isValid).map((r) => ({ rawValue: r.text }))
    },
  }
}

/**
 * Rear camera with BarcodeDetector, or the WASM decoder where the browser
 * lacks it; calls onResult once with the first QR text. Without a camera it
 * calls onUnsupported.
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
    if (!navigator.mediaDevices?.getUserMedia) {
      fail.current()
      return
    }
    const Ctor = window.BarcodeDetector
    const detector = Ctor ? Promise.resolve(new Ctor({ formats: ['qr_code'] })) : wasmDetector()
    Promise.all([detector, navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' }, audio: false })])
      .then(async ([d, s]) => {
        stream = s
        if (stopped || !video.current) {
          s.getTracks().forEach((tr) => tr.stop())
          return
        }
        video.current.srcObject = s
        await video.current.play()
        const tick = async () => {
          if (stopped || !video.current) return
          const codes = await d.detect(video.current).catch(() => [])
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
