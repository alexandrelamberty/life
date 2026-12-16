<script lang="ts">
  // Take a photo or record sound into the item being edited (decision 0087),
  // in the app on every platform: the camera's picture or the microphone's
  // level live, then the photo or the recording to check, again or Insert.
  // The file is attached and its reference inserted at the cursor by the
  // request's save. Closing with a take not inserted asks first (Escape or
  // the backdrop once more discards it).
  import { t } from '../lib/i18n.svelte'
  import Camera from '@lucide/svelte/icons/camera'
  import Circle from '@lucide/svelte/icons/circle'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Square from '@lucide/svelte/icons/square'
  import SwitchCamera from '@lucide/svelte/icons/switch-camera'
  import { onDestroy, onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { humanSize, MAX_ATTACHMENT } from '../lib/attach'
  import { captureName, clock, fitWithin, linuxDesktop, mediaError, PHOTO_QUALITY, PHOTO_SIDE, recordedType, recordingType, type RecordingType } from '../lib/capture'
  import type { CaptureRequest } from '../lib/capturepad.svelte'
  import { message } from '../lib/api'

  let { request, onclose }: { request: CaptureRequest; onclose: () => void } = $props()

  // svelte-ignore state_referenced_locally
  const kind = request.kind
  let stream: MediaStream | null = null
  let error = $state('')
  let starting = $state(true)
  let saving = $state(false)
  let warn = $state(false)
  // The take: a photo or a recording, as a file and a URL to show it.
  let take: { file: File; url: string } | null = $state(null)

  // Photo
  let video: HTMLVideoElement | undefined = $state()
  let cameras: MediaDeviceInfo[] = $state([])
  let camera = $state('')
  let taking = $state(false)
  const linux = linuxDesktop(navigator.userAgent)
  // A 4:3 picture PHOTO_SIDE wide at most: asking for the sensor's full size
  // made the preview, the picture and its insert slow on a phone.
  const size = { width: { ideal: PHOTO_SIDE }, height: { ideal: (PHOTO_SIDE * 3) / 4 } }

  // Sound
  let type: RecordingType | null = null
  let recorder: MediaRecorder | null = null
  let recording = $state(false)
  let started = 0
  let elapsed = $state(0)
  let level = $state(0)
  // The meter shows once it measured sound: an engine whose Web Audio gets
  // nothing from the microphone (WebKitGTK here) still records.
  let heard = $state(false)
  let timer: ReturnType<typeof setInterval> | undefined
  let frame = 0
  let audioCtx: AudioContext | null = null

  onMount(() => {
    start()
  })

  onDestroy(() => {
    stop()
    if (take) URL.revokeObjectURL(take.url)
  })

  function stop() {
    clearInterval(timer)
    cancelAnimationFrame(frame)
    if (recorder && recorder.state !== 'inactive') {
      recorder.ondataavailable = null
      recorder.onstop = null
      recorder.stop()
    }
    stream?.getTracks().forEach((t) => t.stop())
    stream = null
    audioCtx?.close().catch(() => {})
    audioCtx = null
  }

  async function start() {
    stop()
    starting = true
    error = ''
    try {
      if (!navigator.mediaDevices?.getUserMedia) throw new Error(t(kind === 'photo' ? 'capture.no_device.camera' : 'capture.no_device.microphone'))
      if (kind === 'photo') {
        stream = await navigator.mediaDevices.getUserMedia({
          video: camera
            ? { deviceId: { exact: camera }, ...size }
            : { facingMode: { ideal: 'environment' }, ...size },
          audio: false,
        })
        if (video) video.srcObject = stream
        const devices = await navigator.mediaDevices.enumerateDevices().catch(() => [])
        cameras = devices.filter((d) => d.kind === 'videoinput')
        camera = stream.getVideoTracks()[0]?.getSettings().deviceId ?? camera
      } else {
        type = typeof MediaRecorder === 'undefined' ? null : recordingType((m) => MediaRecorder.isTypeSupported(m))
        if (!type) throw new Error(t('capture.cannot_record'))
        stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true }, video: false })
        meter(stream)
      }
    } catch (e) {
      error = mediaError(kind, e, linux)
    } finally {
      starting = false
    }
  }

  // The microphone's level, 0–1, while the dialog is open.
  function meter(s: MediaStream) {
    try {
      audioCtx = new AudioContext()
      audioCtx.resume().catch(() => {}) // made without a click in this frame: may start suspended
      const an = audioCtx.createAnalyser()
      an.fftSize = 512
      audioCtx.createMediaStreamSource(s).connect(an)
      const buf = new Float32Array(an.fftSize)
      const tick = () => {
        an.getFloatTimeDomainData(buf)
        let sum = 0
        for (const v of buf) sum += v * v
        level = Math.min(1, Math.sqrt(sum / buf.length) * 4)
        if (level > 0) heard = true
        frame = requestAnimationFrame(tick)
      }
      tick()
    } catch {
      // No level shown: recording still works.
    }
  }

  function setTake(file: File) {
    if (take) URL.revokeObjectURL(take.url)
    take = { file, url: URL.createObjectURL(file) }
    warn = false
  }

  function snap() {
    if (!video || !video.videoWidth || taking) return
    taking = true
    const { width, height } = fitWithin(video.videoWidth, video.videoHeight, PHOTO_SIDE)
    const c = document.createElement('canvas')
    c.width = width
    c.height = height
    c.getContext('2d')?.drawImage(video, 0, 0, width, height)
    c.toBlob(
      (b) => {
        taking = false
        if (b) setTake(new File([b], captureName('photo', 'jpg'), { type: 'image/jpeg' }))
      },
      'image/jpeg',
      PHOTO_QUALITY,
    )
  }

  function nextCamera() {
    if (cameras.length < 2) return
    const i = cameras.findIndex((c) => c.deviceId === camera)
    camera = cameras[(i + 1) % cameras.length].deviceId
    start()
  }

  function record() {
    if (!stream || !type) return
    audioCtx?.resume().catch(() => {}) // a click: the level starts if the context waited for one
    const chunks: Blob[] = []
    const t = type
    try {
      recorder = new MediaRecorder(stream, { mimeType: t.mime })
    } catch (e) {
      error = mediaError('audio', e)
      return
    }
    recorder.ondataavailable = (e) => {
      if (e.data.size) chunks.push(e.data)
    }
    recorder.onstop = async () => {
      recording = false
      clearInterval(timer)
      const blob = new Blob(chunks)
      const got = recordedType(new Uint8Array(await blob.slice(0, 12).arrayBuffer()), t)
      setTake(new File([blob], captureName('audio', got.ext), { type: got.mime }))
    }
    recorder.start(1000)
    recording = true
    started = Date.now()
    elapsed = 0
    timer = setInterval(() => (elapsed = Date.now() - started), 250)
  }

  function finish() {
    if (recorder && recorder.state !== 'inactive') recorder.stop()
  }

  function again() {
    if (take) URL.revokeObjectURL(take.url)
    take = null
    warn = false
    if (kind === 'photo' && video && stream) video.srcObject = stream
  }

  async function insert() {
    if (!take || saving) return
    if (take.file.size > MAX_ATTACHMENT) {
      error = t('capture.too_big', { size: humanSize(MAX_ATTACHMENT) })
      return
    }
    saving = true
    error = ''
    try {
      await request.save(take.file)
      onclose()
    } catch (e) {
      error = message(e)
    } finally {
      saving = false
    }
  }

  function close() {
    if (recording) {
      finish()
      return
    }
    if (take && !warn) {
      warn = true
      return
    }
    onclose()
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'Enter' && take) {
      e.preventDefault()
      insert()
    } else if (e.key === ' ' && !take && (e.target as HTMLElement)?.tagName !== 'BUTTON') {
      e.preventDefault()
      if (kind === 'photo') snap()
      else if (recording) finish()
      else record()
    }
  }

  // The live picture: a new <video> after a retake gets the stream again.
  $effect(() => {
    if (video && stream && !take) video.srcObject = stream
  })
</script>

<Dialog labelledby="capture-title" onclose={close} onkey={keys} width={kind === 'photo' ? '44rem' : '30rem'}>
  <h2 id="capture-title">{kind === 'photo' ? t('capture.photo') : t('capture.audio')}</h2>
  {#if !(error && kind === 'photo' && !take)}
  <div class="stage" class:photo={kind === 'photo'}>
    {#if take && kind === 'photo'}
      <img src={take.url} alt={t('capture.taken')} />
    {:else if take}
      <!-- svelte-ignore a11y_media_has_caption -->
      <audio src={take.url} controls></audio>
      <p class="muted small">{take.file.name} · {humanSize(take.file.size)}</p>
    {:else if kind === 'photo'}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video bind:this={video} autoplay playsinline muted></video>
      {#if starting}<p class="muted over">{t('capture.starting.camera')}</p>{/if}
    {:else}
      {#if heard}<div class="meter" aria-hidden="true"><span style:width="{Math.round(level * 100)}%"></span></div>{/if}
      <p class="time" class:on={recording}>{#if recording}<Circle size={12} fill="currentColor" />{/if}{clock(elapsed)}</p>
      {#if starting}<p class="muted small">{t('capture.starting.microphone')}</p>{/if}
    {/if}
  </div>
  {/if}
  {#if error}<p class="error small">{error}</p>{/if}
  {#if warn}<p class="warn small">{t(kind === 'photo' ? 'capture.warn.photo' : 'capture.warn.audio')}</p>{/if}
  <div class="row actions">
    {#if kind === 'photo' && !take && cameras.length > 1}
      <button onclick={nextCamera} title={t('capture.switch.title')}><SwitchCamera size={15} /> {t('capture.switch')}</button>
    {/if}
    <span class="spacer"></span>
    <button onclick={onclose}>{t('common.cancel')}</button>
    {#if take}
      <button onclick={again}><RefreshCw size={15} /> {kind === 'photo' ? t('capture.retake') : t('capture.record_again')}</button>
      <button class="primary" onclick={insert} disabled={saving}>{saving ? t('capture.inserting') : t('capture.insert')}</button>
    {:else if kind === 'photo'}
      <button class="primary" onclick={snap} disabled={starting || taking || !!error}><Camera size={15} /> {taking ? t('capture.taking') : t('capture.take')}</button>
    {:else if recording}
      <button class="primary" onclick={finish}><Square size={14} fill="currentColor" /> {t('capture.stop')}</button>
    {:else}
      <button class="primary" onclick={record} disabled={starting || !!error}><Circle size={14} fill="currentColor" /> {t('capture.record')}</button>
    {/if}
  </div>
</Dialog>

<style>
  .stage {
    position: relative;
    display: grid;
    place-items: center;
    gap: 0.6rem;
    min-height: 8rem;
    margin-top: 0.6rem;
  }
  .stage.photo {
    height: min(30rem, 55vh);
    background: #000;
    border-radius: var(--radius);
    overflow: hidden;
  }
  video,
  img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .over {
    position: absolute;
    color: #ddd;
  }
  audio {
    width: 100%;
  }
  .meter {
    width: 100%;
    height: 0.5rem;
    border-radius: 0.25rem;
    background: var(--bg-alt);
    overflow: hidden;
  }
  .meter span {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width 80ms linear;
  }
  .time {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0;
    font: 1.6rem var(--mono);
    color: var(--fg-muted);
  }
  .time.on {
    color: var(--danger);
  }
  .row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.8rem;
  }
  .row button {
    display: inline-flex;
    align-items: center;
    gap: 0.35em;
  }
  .spacer {
    flex: 1;
  }
  .small {
    font-size: 0.85em;
    margin: 0.4rem 0 0;
  }
  .warn {
    color: var(--warning, var(--danger));
  }
</style>
