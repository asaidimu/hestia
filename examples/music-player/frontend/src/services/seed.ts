import type { BlobRef } from "../domain/types";
import { NAMESPACES } from "../domain/names";
import type { Backend } from "./hestia";

const SAMPLE_RATE = 8000;

/**
 * Build a mono 16-bit PCM WAV containing a sine tone with a short fade in/out.
 * Used so the demo catalogue has real, playable audio without shipping assets.
 */
export function makeToneWav(frequencyHz: number, seconds: number): ArrayBuffer {
  const sampleCount = Math.floor(SAMPLE_RATE * seconds);
  const dataBytes = sampleCount * 2;
  const buffer = new ArrayBuffer(44 + dataBytes);
  const view = new DataView(buffer);

  const writeText = (offset: number, text: string): void => {
    for (let i = 0; i < text.length; i++) {
      view.setUint8(offset + i, text.charCodeAt(i));
    }
  };

  writeText(0, "RIFF");
  view.setUint32(4, 36 + dataBytes, true);
  writeText(8, "WAVE");
  writeText(12, "fmt ");
  view.setUint32(16, 16, true); // fmt chunk size
  view.setUint16(20, 1, true); // PCM
  view.setUint16(22, 1, true); // mono
  view.setUint32(24, SAMPLE_RATE, true);
  view.setUint32(28, SAMPLE_RATE * 2, true); // byte rate
  view.setUint16(32, 2, true); // block align
  view.setUint16(34, 16, true); // bits per sample
  writeText(36, "data");
  view.setUint32(40, dataBytes, true);

  const fadeSamples = Math.floor(SAMPLE_RATE * 0.05);
  for (let i = 0; i < sampleCount; i++) {
    const fadeIn = Math.min(1, i / fadeSamples);
    const fadeOut = Math.min(1, (sampleCount - i) / fadeSamples);
    const amplitude = 0.4 * Math.min(fadeIn, fadeOut);
    const sample = Math.sin((2 * Math.PI * frequencyHz * i) / SAMPLE_RATE);
    view.setInt16(44 + i * 2, Math.round(sample * amplitude * 32767), true);
  }

  return buffer;
}

async function uploadTone(
  backend: Backend,
  key: string,
  frequencyHz: number,
  seconds: number,
): Promise<BlobRef> {
  const file = new File([makeToneWav(frequencyHz, seconds)], key, {
    type: "audio/wav",
  });
  await backend.api.blobs.namespace(NAMESPACES.audio).upload(file, {
    key,
    contentType: "audio/wav",
    overwrite: true,
  });
  return { namespace: NAMESPACES.audio, key };
}

/** Unwrap a create result, which the SDK types as possibly undefined. */
function created<T>(doc: T | undefined, what: string): T {
  if (!doc) throw new Error(`Failed to create ${what}`);
  return doc;
}

/**
 * Populate an empty backend with a small demo catalogue: one artist with one
 * album of three tracks, and one podcast show with two episodes.
 *
 * Idempotent: does nothing if any artist already exists.
 *
 * @returns `true` if data was seeded, `false` if the backend already had data.
 */
export async function seedDemoCatalogue(backend: Backend): Promise<boolean> {
  const { stores, userId } = backend;

  const existing = await stores.artists.find();
  if (existing.data.length > 0) return false;

  /* Music */
  const artist = created(
    await stores.artists.create({
      data: {
        name: "Nairobi Signal",
        bio: "Instrumental electronica recorded entirely on pure sine waves.",
      },
    }),
    "artist",
  );

  const album = created(
    await stores.albums.create({
      data: { title: "Test Tones", artistId: artist.id(), year: 2026 },
    }),
    "album",
  );

  const trackSpecs = [
    { title: "A440", hz: 440, seconds: 6 },
    { title: "Middle C", hz: 261.63, seconds: 8 },
    { title: "High E", hz: 659.25, seconds: 5 },
  ];

  for (const [index, spec] of trackSpecs.entries()) {
    const audio = await uploadTone(
      backend,
      `tracks/${album.id()}-${index + 1}.wav`,
      spec.hz,
      spec.seconds,
    );
    await stores.tracks.create({
      data: {
        title: spec.title,
        artistId: artist.id(),
        albumId: album.id(),
        trackNumber: index + 1,
        durationSec: spec.seconds,
        genre: "Electronic",
        audio,
        playCount: 0,
      },
    });
  }

  /* Podcasts */
  const show = created(
    await stores.shows.create({
      data: {
        title: "The Tuning Fork",
        author: "Nairobi Signal",
        description: "Short episodes about sound, one frequency at a time.",
        language: "en",
        category: "Science",
      },
    }),
    "show",
  );

  const episodeSpecs = [
    { title: "Why 440 Hz?", hz: 440, seconds: 10, publishedAt: "2026-10-01T06:00:00Z" },
    { title: "Octaves", hz: 880, seconds: 12, publishedAt: "2026-10-08T06:00:00Z" },
  ];

  for (const [index, spec] of episodeSpecs.entries()) {
    const audio = await uploadTone(
      backend,
      `episodes/${show.id()}-${index + 1}.wav`,
      spec.hz,
      spec.seconds,
    );
    await stores.episodes.create({
      data: {
        showId: show.id(),
        title: spec.title,
        description: `Episode ${index + 1} of The Tuning Fork.`,
        publishedAt: spec.publishedAt,
        durationSec: spec.seconds,
        season: 1,
        episodeNumber: index + 1,
        audio,
      },
    });
  }

  await stores.subscriptions.create({
    data: {
      userId,
      showId: show.id(),
      subscribedAt: new Date().toISOString(),
    },
  });

  return true;
}
