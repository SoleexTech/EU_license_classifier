// Copyright 2026 Soleex BV
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package modellicense finds open-weight AI models on disk and collects the
// evidence of their license: the values that model cards and GGUF headers
// declare, the license, notice and use-policy texts next to the weights,
// and the models they were derived from. It reads Hugging Face caches and
// model folders, GGUF and safetensors files, and the Ollama model store.
//
// Every text is classified with this module's corpus and the catalogue. A
// text that is an SPDX license or OpenMDW is identified; a text with
// changes or additional terms, a custom model license, a text that is not
// identified, a missing text and a label that disagrees with the text are
// findings that need a person's review. Custom model licenses are not in
// the corpus: most of them only allow passing their text on with the
// model, so the catalogue holds their fingerprints (see
// docs/model-licenses.md).
//
// For each custom license the report lists its conditions, each with the
// clause quoted from the model's own file. Given a Profile of the company,
// each condition applies, does not apply or needs review. A model with no
// license of its own reports its base model's license as inherited, which
// is not confirmed: no file of the model says so. Each model gets a flag
// for the license condition of the EU AI Act's open-source exemption. BOM
// writes a report as a CycloneDX bill of materials.
//
// One rule holds for every result: what the scanner does not know is never
// reported as "identified", "does not apply" or "likely met". A fact that
// is not known needs review.
//
// The readers treat model files as untrusted input. They parse headers and
// small text files only, never tensor data; they never open PyTorch files,
// which are pickles; they follow links only inside the folder being
// scanned; and every size and count they read is bounded. In an Ollama
// store they check the digest of every license layer, and of every
// manifest that is stored as a blob. The header of a model layer is read
// without that check, because the layer is gigabytes large;
// Options.VerifyAllBlobs (-verify_blobs) checks the model layers too.
// Nothing is fetched from the network.
//
// The result is input for a human review, not legal advice.
package modellicense
