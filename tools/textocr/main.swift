// textocr reads all the text of images with the macOS Vision text
// recognizer. It needs no install: Vision is part of macOS.
//
// Usage: textocr [custom-words-file] < paths
//
// It reads image paths from stdin, one per line. For each image it writes
// one JSON line with the text lines, top to bottom. The kfdata scan-cards
// command uses it to read the deck name on a card back. The optional file
// gives custom words (for example the deck names), one per line.
import CoreImage
import Foundation
import Vision

struct Line: Codable {
    let text: String
    let conf: Float
}

struct Result: Codable {
    let path: String
    let lines: [Line]
    let error: String?
}

let ctx = CIContext()

let words: [String] = {
    guard CommandLine.arguments.count > 1,
          let s = try? String(contentsOfFile: CommandLine.arguments[1], encoding: .utf8) else { return [] }
    let names = s.split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
    return names + names.flatMap { $0.split(separator: " ").map(String.init) }
}()

func ocr(_ path: String) -> Result {
    guard let src = CIImage(contentsOf: URL(fileURLWithPath: path)),
          let cg = ctx.createCGImage(src, from: src.extent) else {
        return Result(path: path, lines: [], error: "cannot read the image")
    }
    let req = VNRecognizeTextRequest()
    req.recognitionLevel = .accurate
    req.usesLanguageCorrection = !words.isEmpty
    if !words.isEmpty { req.customWords = words }
    do {
        try VNImageRequestHandler(cgImage: cg).perform([req])
    } catch {
        return Result(path: path, lines: [], error: error.localizedDescription)
    }
    // Vision has the origin at the bottom left: a larger y is higher.
    let obs = (req.results ?? []).sorted { $0.boundingBox.midY > $1.boundingBox.midY }
    let lines = obs.compactMap { $0.topCandidates(1).first }
        .map { Line(text: $0.string, conf: $0.confidence) }
    return Result(path: path, lines: lines, error: nil)
}

let enc = JSONEncoder()
while let line = readLine() {
    let p = line.trimmingCharacters(in: .whitespaces)
    if p.isEmpty { continue }
    FileHandle.standardOutput.write(try! enc.encode(ocr(p)) + "\n".data(using: .utf8)!)
}
