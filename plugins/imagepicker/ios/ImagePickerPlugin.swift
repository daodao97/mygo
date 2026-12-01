import AVFoundation
import Photos
import PhotosUI
import UIKit
import UniformTypeIdentifiers

final class ImagePickerPlugin: NSObject, MyGoPlugin, PHPickerViewControllerDelegate, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
    private var picking: PluginReply?
    private var capturing: PluginReply?

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "pick":
            picking = reply
            var cfg = PHPickerConfiguration()
            switch args["kind"] as? String {
            case "videos": cfg.filter = .videos
            case "any": cfg.filter = .any(of: [.images, .videos])
            default: cfg.filter = .images
            }
            let limit = args["limit"] as? Int ?? 1
            cfg.selectionLimit = limit < 0 ? 0 : limit
            let vc = PHPickerViewController(configuration: cfg)
            vc.delegate = self
            PluginHost.present(vc)
        case "capture":
            guard UIImagePickerController.isSourceTypeAvailable(.camera) else {
                reply(.failure(PluginFailure("NoCamera", "the device has no camera")))
                return
            }
            capturing = reply
            let vc = UIImagePickerController()
            vc.sourceType = .camera
            vc.delegate = self
            PluginHost.present(vc)
        case "recent":
            recent(args, reply)
        case "export":
            export(args["id"] as? String ?? "", reply)
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    // recent asks for the library, the first time, and replies with its
    // newest photos and videos, each a thumbnail written to the temporary
    // directory: none when the person declined.
    private func recent(_ args: [String: Any], _ reply: @escaping PluginReply) {
        let limit = max(1, args["limit"] as? Int ?? 30)
        let side = CGFloat(args["size"] as? Double ?? 200)
        let kind = args["kind"] as? String ?? "images"
        let answer: (PHAuthorizationStatus) -> Void = { status in
            let access: String
            switch status {
            case .authorized: access = "full"
            case .limited: access = "limited"
            default:
                DispatchQueue.main.async { reply(.success(["access": "denied", "items": []])) }
                return
            }
            let options = PHFetchOptions()
            options.sortDescriptors = [NSSortDescriptor(key: "creationDate", ascending: false)]
            options.fetchLimit = limit
            switch kind {
            case "videos": options.predicate = NSPredicate(format: "mediaType == %d", PHAssetMediaType.video.rawValue)
            case "any": options.predicate = NSPredicate(format: "mediaType == %d OR mediaType == %d", PHAssetMediaType.image.rawValue, PHAssetMediaType.video.rawValue)
            default: options.predicate = NSPredicate(format: "mediaType == %d", PHAssetMediaType.image.rawValue)
            }
            let assets = PHAsset.fetchAssets(with: options)
            let dir = NSTemporaryDirectory() + "mygo-recent"
            try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
            let scale = UIScreen.main.scale
            let target = CGSize(width: side * scale, height: side * scale)
            let request = PHImageRequestOptions()
            request.deliveryMode = .highQualityFormat
            request.resizeMode = .fast
            request.isNetworkAccessAllowed = true
            request.isSynchronous = false
            let group = DispatchGroup()
            let lock = NSLock()
            var items = [[String: Any]?](repeating: nil, count: assets.count)
            assets.enumerateObjects { asset, i, _ in
                group.enter()
                PHImageManager.default().requestImage(for: asset, targetSize: target, contentMode: .aspectFill, options: request) { image, _ in
                    defer { group.leave() }
                    guard let image, let jpeg = image.jpegData(compressionQuality: 0.8) else { return }
                    let name = asset.localIdentifier.replacingOccurrences(of: "/", with: "_")
                    let path = dir + "/" + name + "-\(Int(side)).jpg"
                    guard (try? jpeg.write(to: URL(fileURLWithPath: path))) != nil else { return }
                    lock.lock()
                    items[i] = ["id": asset.localIdentifier, "thumbnail": path, "video": asset.mediaType == .video, "duration": asset.duration]
                    lock.unlock()
                }
            }
            group.notify(queue: .main) { reply(.success(["access": access, "items": items.compactMap { $0 }])) }
        }
        let status = PHPhotoLibrary.authorizationStatus(for: .readWrite)
        if status == .notDetermined {
            PHPhotoLibrary.requestAuthorization(for: .readWrite, handler: answer)
        } else {
            answer(status)
        }
    }

    // export writes the photo or video of a library item to the temporary
    // directory, as it is, and replies with its path.
    private func export(_ id: String, _ reply: @escaping PluginReply) {
        guard let asset = PHAsset.fetchAssets(withLocalIdentifiers: [id], options: nil).firstObject else {
            reply(.failure(PluginFailure("NotFound", "no such item in the library")))
            return
        }
        let dir = NSTemporaryDirectory() + UUID().uuidString
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        let done: (String?, String?) -> Void = { path, failure in
            DispatchQueue.main.async {
                if let path { reply(.success(["path": path])) } else { reply(.failure(PluginFailure("Failed", failure ?? "unable to export"))) }
            }
        }
        if asset.mediaType == .video {
            let options = PHVideoRequestOptions()
            options.isNetworkAccessAllowed = true
            options.version = .current
            PHImageManager.default().requestAVAsset(forVideo: asset, options: options) { av, _, _ in
                guard let url = (av as? AVURLAsset)?.url else { return done(nil, "the video is not a file") }
                let to = URL(fileURLWithPath: dir).appendingPathComponent(url.lastPathComponent)
                do { try FileManager.default.copyItem(at: url, to: to); done(to.path, nil) } catch { done(nil, error.localizedDescription) }
            }
            return
        }
        let options = PHImageRequestOptions()
        options.isNetworkAccessAllowed = true
        options.version = .current
        options.deliveryMode = .highQualityFormat
        PHImageManager.default().requestImageDataAndOrientation(for: asset, options: options) { data, uti, _, _ in
            guard let data else { return done(nil, "no image data") }
            let ext = uti.flatMap { UTType($0)?.preferredFilenameExtension } ?? "jpg"
            let name = (PHAssetResource.assetResources(for: asset).first?.originalFilename as NSString?)?.deletingPathExtension ?? "photo"
            let to = URL(fileURLWithPath: dir).appendingPathComponent(name + "." + ext)
            do { try data.write(to: to); done(to.path, nil) } catch { done(nil, error.localizedDescription) }
        }
    }

    func picker(_ vc: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
        vc.dismiss(animated: true)
        guard let reply = picking else { return }
        picking = nil
        let group = DispatchGroup()
        let dir = NSTemporaryDirectory() + UUID().uuidString
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        var paths = [String?](repeating: nil, count: results.count)
        let lock = NSLock()
        for (i, r) in results.enumerated() {
            let p = r.itemProvider
            guard let type = p.registeredTypeIdentifiers.first else { continue }
            group.enter()
            p.loadFileRepresentation(forTypeIdentifier: type) { url, _ in
                defer { group.leave() }
                guard let url else { return }
                let to = URL(fileURLWithPath: dir).appendingPathComponent("\(i)-" + url.lastPathComponent)
                if (try? FileManager.default.copyItem(at: url, to: to)) != nil {
                    lock.lock()
                    paths[i] = to.path
                    lock.unlock()
                }
            }
        }
        group.notify(queue: .main) { reply(.success(["paths": paths.compactMap { $0 }])) }
    }

    func imagePickerController(_ vc: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
        vc.dismiss(animated: true)
        guard let reply = capturing else { return }
        capturing = nil
        guard let image = info[.originalImage] as? UIImage, let jpeg = image.jpegData(compressionQuality: 0.9) else {
            reply(.failure(PluginFailure("Failed", "no photo")))
            return
        }
        let path = NSTemporaryDirectory() + UUID().uuidString + ".jpg"
        do {
            try jpeg.write(to: URL(fileURLWithPath: path))
            reply(.success(["path": path]))
        } catch {
            reply(.failure(PluginFailure("Failed", error.localizedDescription)))
        }
    }

    func imagePickerControllerDidCancel(_ vc: UIImagePickerController) {
        vc.dismiss(animated: true)
        capturing?(.success(["path": ""]))
        capturing = nil
    }
}
