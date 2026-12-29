import Foundation
import StoreKit

func makeStore() throws -> any Store { AppStoreProducts() }

struct StoreFailure: LocalizedError {
    let errorDescription: String?
    init(_ s: String) { errorDescription = s }
}

final class AppStoreProducts: Store, @unchecked Sendable {
    func price(id: String) async throws -> String {
        try await Product.products(for: [id]).first?.displayPrice ?? ""
    }

    /// By the transactions the device has, whose signatures StoreKit checks
    /// here. A refund takes the product off the list.
    func owned(id: String) async throws -> Bool {
        for await result in Transaction.currentEntitlements {
            if case .verified(let t) = result, t.productID == id, t.revocationDate == nil { return true }
        }
        return false
    }

    /// purchase shows its sheet over the app's window, which it finds by
    /// itself while the app has one.
    @MainActor func buy(id: String) async throws -> String {
        guard let product = try await Product.products(for: [id]).first else {
            throw StoreFailure("the App Store has no product \(id)")
        }
        switch try await product.purchase() {
        case .success(let result):
            guard case .verified(let t) = result else {
                throw StoreFailure("the purchase's signature does not verify")
            }
            // Finished at once: the app keeps nothing that has to be given
            // first, it asks owned.
            await t.finish()
            return "bought"
        case .pending: return "pending"
        case .userCancelled: return "canceled"
        @unknown default: throw StoreFailure("the App Store answered something unknown")
        }
    }

    func restore(id: String) async throws -> Bool {
        do {
            try await AppStore.sync()
        } catch StoreKitError.userCancelled {
            // Not signed in: what the device knows is all there is to go by.
        }
        return try await owned(id: id)
    }

    func onChange(f: @escaping @Sendable () -> Void) -> any Closer {
        let task = Task.detached {
            for await result in Transaction.updates {
                if case .verified(let t) = result { await t.finish() }
                f()
            }
        }
        return NativeCloser { task.cancel() }
    }
}
