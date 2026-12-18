"""Fun-CosyVoice3-0.5B-2512 on-demand runtime server speaking the speech_runtime v1 protocol."""
from __future__ import annotations

from contextlib import nullcontext
import hashlib
import os
from pathlib import Path
import signal
import subprocess
import sys
import time

import numpy as np
import soundfile as sf
import torch
import uvicorn

ENV_ROOT = Path(os.environ.get("COSYVOICE3_ENV_ROOT", "/models/cosyvoice3-d13/env"))
for p in (
    str(ENV_ROOT / "src"),
    str(ENV_ROOT / "site-packages"),
):
    if p not in sys.path:
        sys.path.insert(0, p)

import speech_runtime.domain as rt_domain
from speech_runtime.asr import (
    WHISPER_EOT,
    WHISPER_NO_TIMESTAMPS,
    WhisperSmallASR,
    verify_asr_models,
)
from speech_runtime.audio import digest_file, pcm16_with_headroom
from speech_runtime.server import create_app

SUPPORTED_LANGUAGES = ["zh-CN", "yue-HK", "ja-JP", "ko-KR", "en-US"]
COSY_MANIFEST_SHA256 = "e3a7aeed5a0cf900079f68a4050001f36e7ef5effbd01ccf0f93cadeabea7035"

# Expand in-memory contract schema for cosyvoice3 multilingual runtime
rt_domain.CONTRACT["$defs"]["create"]["properties"]["language"] = {"enum": SUPPORTED_LANGUAGES}

WHISPER_LANG_TOKENS = {
    "zh-CN": 50260,
    "yue-HK": 50260,
    "en-US": 50259,
    "ja-JP": 50266,
    "ko-KR": 50264,
}

JA_PHRASE_KATAKANA = {
    "ありがとうございました": "アリガトー ゴザイマシタ",
    "ありがとうございます": "アリガトー ゴザイマス",
}


def _to_japanese_katakana(text: str) -> str:
    out = text
    for k, v in JA_PHRASE_KATAKANA.items():
        out = out.replace(k, v)
    chars = []
    for ch in out:
        code = ord(ch)
        if 0x3041 <= code <= 0x3096:
            chars.append(chr(code + 0x60))
        else:
            chars.append(ch)
    return "".join(chars)


class MultilingualWhisperSmallASR(WhisperSmallASR):
    def __init__(self, root: Path | str):
        super().__init__(root)
        self.current_language = "zh-CN"

    def unload(self):
        self.model = None
        self.ready = False

    def _transcribe_chunk(self, samples_16k) -> str:
        lang = getattr(self, "current_language", "zh-CN") or "zh-CN"
        if lang == "zh-CN":
            return super()._transcribe_chunk(samples_16k)
        import math
        import torch
        import torch.nn.functional as F

        n_samples = 480000
        audio = torch.as_tensor(samples_16k, dtype=torch.float32, device=self.device)
        if audio.shape[-1] > n_samples:
            audio = audio[:n_samples]
        elif audio.shape[-1] < n_samples:
            audio = F.pad(audio, (0, n_samples - audio.shape[-1]))

        window = torch.hann_window(400, device=self.device)
        stft = torch.stft(audio, 400, 160, window=window, return_complex=True)
        magnitudes = stft[..., :-1].abs() ** 2
        mel_spec = self.mel_filters @ magnitudes
        log_spec = torch.clamp(mel_spec, min=1e-10).log10()
        log_spec = torch.maximum(log_spec, log_spec.max() - 8.0)
        log_spec = (log_spec + 4.0) / 4.0
        if self.device and self.device.startswith("cuda"):
            log_spec = log_spec.half()

        lang_tok = WHISPER_LANG_TOKENS.get(lang, 50260)
        with torch.inference_mode():
            audio_features = self.model.encoder(log_spec.unsqueeze(0))
            tokens = [50258, lang_tok, 50359, WHISPER_NO_TIMESTAMPS]
            generated: list[int] = []
            for _ in range(192):
                x = torch.tensor([tokens], dtype=torch.long, device=self.device)
                logits = self.model.decoder(x, audio_features)[0, -1]
                logits[WHISPER_EOT + 1 :] = -math.inf
                next_token = int(torch.argmax(logits).item())
                if next_token == WHISPER_EOT:
                    break
                generated.append(next_token)
                tokens.append(next_token)
                if len(generated) >= 8 and len(set(generated[-8:])) == 1:
                    break
        raw_bytes = b"".join(self.vocab.get(t, b"") for t in generated if t < WHISPER_EOT)
        return raw_bytes.decode("utf-8", errors="replace").strip()


class CosyVoice3Engine:
    engine_id = "cosyvoice3"
    supported_languages = list(SUPPORTED_LANGUAGES)
    emotion_inputs = ["emotion_text"]

    def __init__(self, model_root: Path | str):
        self.root = Path(model_root)
        self.model = None
        self.load_seconds = None
        self.asr_root = Path(os.environ.get("SPEECH_ASR_MODEL_ROOT", "/models-asr"))
        self.asr = MultilingualWhisperSmallASR(self.asr_root)
        self._ref_16k_dir = Path("/tmp/cosyvoice3-refs-16k")
        self._ref_16k_dir.mkdir(parents=True, exist_ok=True)

    def load(self):
        if not torch.cuda.is_available():
            raise RuntimeError("cuda_required")
        manifest = self.root / "manifest.lock.json"
        if not manifest.is_file() or digest_file(manifest) != COSY_MANIFEST_SHA256:
            raise RuntimeError("model_manifest_integrity_failed")
        verify_asr_models(self.asr_root)
        started = time.monotonic()
        from cosyvoice.cli.cosyvoice import AutoModel

        self.model = AutoModel(model_dir=str(self.root), fp16=True)
        self.asr.load()
        self.load_seconds = round(time.monotonic() - started, 4)

    def unload(self):
        self.model = None
        if self.asr is not None:
            self.asr.unload()
        if torch.cuda.is_available():
            torch.cuda.empty_cache()

    def _ensure_16k_ref(self, reference: Path) -> Path:
        ref_sha = hashlib.sha256(reference.read_bytes()).hexdigest()[:24]
        target = self._ref_16k_dir / f"{ref_sha}_16k.wav"
        if not target.is_file():
            subprocess.run(
                [
                    "ffmpeg",
                    "-y",
                    "-nostdin",
                    "-v",
                    "error",
                    "-i",
                    str(reference),
                    "-vn",
                    "-sn",
                    "-dn",
                    "-ac",
                    "1",
                    "-ar",
                    "16000",
                    "-c:a",
                    "pcm_s16le",
                    str(target),
                ],
                check=True,
            )
        return target

    def generate(self, reference: Path, inputs: dict, output: Path, emo_reference: Path | None = None) -> dict:
        if self.model is None:
            self.load()
        lang = inputs.get("language", "zh-CN")
        self.asr.current_language = lang
        text = inputs["text"]
        emo_text = (inputs.get("emotion_text") or "").strip()
        seed = int(inputs.get("seed", 1986))
        torch.manual_seed(seed)
        torch.cuda.manual_seed_all(seed)
        np.random.seed(seed % (2**32 - 1))

        ref_16k = self._ensure_16k_ref(Path(reference))
        torch.cuda.reset_peak_memory_stats()
        if lang == "yue-HK":
            instr = (
                f"You are a helpful assistant. 请用广东话表达。{emo_text}<|endofprompt|>"
                if emo_text
                else "You are a helpful assistant. 请用广东话表达。<|endofprompt|>"
            )
            inference_method = "inference_instruct2"
            gen = self.model.inference_instruct2(text, instr, str(ref_16k), stream=False)
        elif lang == "zh-CN":
            instr = (
                f"You are a helpful assistant. {emo_text}<|endofprompt|>"
                if emo_text
                else "You are a helpful assistant.<|endofprompt|>"
            )
            inference_method = "inference_instruct2"
            gen = self.model.inference_instruct2(text, instr, str(ref_16k), stream=False)
        else:
            synth_text = _to_japanese_katakana(text) if lang == "ja-JP" else text
            if emo_text:
                instr = f"You are a helpful assistant. {emo_text}<|endofprompt|>"
                inference_method = "inference_instruct2"
                gen = self.model.inference_instruct2(synth_text, instr, str(ref_16k), stream=False)
            else:
                instr = "You are a helpful assistant.<|endofprompt|>"
                inference_method = "inference_cross_lingual"
                gen = self.model.inference_cross_lingual(
                    instr + synth_text,
                    str(ref_16k),
                    stream=False,
                )
        chunks = [item["tts_speech"].detach().cpu().numpy().squeeze() for item in gen]
        if not chunks:
            raise RuntimeError("empty_audio_generated")
        wav_np = np.concatenate(chunks, axis=-1) if len(chunks) > 1 else chunks[0]
        pcm16 = pcm16_with_headroom(wav_np * 32767.0)
        sf.write(str(output), pcm16, int(self.model.sample_rate), subtype="PCM_16")
        return {
            "engine": "cosyvoice3",
            "language": lang,
            "inference_method": inference_method,
            "instruction_sha256": hashlib.sha256(instr.encode("utf-8")).hexdigest(),
            "emotion_instruction_applied": bool(emo_text),
            "device": torch.cuda.get_device_name(0),
            "cuda_version": torch.version.cuda,
            "torch_version": torch.__version__,
            "load_seconds": self.load_seconds,
            "max_memory_allocated_bytes": int(torch.cuda.max_memory_allocated()),
            "resolved_emotion_vector": None,
        }


def build_cosyvoice3_app():
    token = os.environ.get("SPEECH_RUNTIME_TOKEN", "")
    if len(token) < 32 or any(c.isspace() for c in token):
        raise RuntimeError("invalid_runtime_token")
    task_root = Path(os.environ.get("SPEECH_TASK_ROOT", "/data/cosyvoice3-runtime"))
    model_root = Path(
        os.environ.get("SPEECH_MODEL_ROOT", "/models/cosyvoice3-d13/Fun-CosyVoice3-0.5B-2512")
    )
    engine = CosyVoice3Engine(model_root)
    app = create_app(
        task_root,
        token,
        model_root,
        engine=engine,
        model_hash=COSY_MANIFEST_SHA256,
        start_worker=True,
    )

    # Override /v1/capabilities response fields for cosyvoice3 (including FastAPI dependant.call)
    for route in app.router.routes:
        if getattr(route, "path", None) == "/v1/capabilities":
            orig_endpoint = route.endpoint

            def wrapped_capabilities():
                res = orig_endpoint()
                if isinstance(res, dict):
                    res["engine"] = "cosyvoice3"
                    res["languages"] = list(SUPPORTED_LANGUAGES)
                    res["emotion_inputs"] = ["emotion_text"]
                    res.pop("emotion_vector_order", None)
                return res

            route.endpoint = wrapped_capabilities
            if hasattr(route, "dependant") and hasattr(route.dependant, "call"):
                route.dependant.call = wrapped_capabilities
            break
    return app


def main():
    app = build_cosyvoice3_app()
    server = uvicorn.Server(uvicorn.Config(app, host="0.0.0.0", port=8080, access_log=False))
    server.capture_signals = nullcontext

    def handle_signal(*_):
        server.should_exit = True

    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, handle_signal)
    server.run()


if __name__ == "__main__":
    main()
