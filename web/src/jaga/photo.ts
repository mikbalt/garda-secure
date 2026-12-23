/** The damaged-QR photo (D-196): a JPEG of at most 150 KB, scaled to 1280 px, then lower quality or smaller until it fits. */
export async function compressPhoto(file: Blob, max = 150_000): Promise<Blob> {
  const img = await createImageBitmap(file)
  let scale = Math.min(1, 1280 / Math.max(img.width, img.height))
  for (;;) {
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(img.width * scale)
    canvas.height = Math.round(img.height * scale)
    if (canvas.width < 160) throw new Error('photo cannot be reduced')
    canvas.getContext('2d')?.drawImage(img, 0, 0, canvas.width, canvas.height)
    for (const q of [0.8, 0.65, 0.5]) {
      const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', q))
      if (blob && blob.size <= max) return blob
    }
    scale *= 0.75
  }
}
