import SwiftUI
import PhotosUI
import UIKit
import FamilyHubKit

/// The signed-in person's photo and sign-out.
struct AccountView: View {
    let apiClient: any APIClientProtocol
    @Binding var user: User?
    @Binding var avatarRefreshID: UUID
    let onSignOut: () -> Void

    @Environment(AuthManager.self) private var authManager

    @State private var photoPickerItem: PhotosPickerItem?
    @State private var photoToCrop: UIImage?
    @State private var isCropPresented = false
    @State private var isUploadingAvatar = false
    @State private var actionError: APIError?
    @State private var confirmRemovePhoto = false

    var body: some View {
        List {
            photoSection
            Section {
                Button(role: .destructive) { Task { await signOut() } } label: {
                    Text("Sign Out").font(.body.weight(.medium))
                }
            }
            .listRowBackground(AppTheme.surface)
        }
        .listStyle(.insetGrouped)
        .appListStyle()
        .navigationTitle("Your account")
        .navigationBarTitleDisplayMode(.large)
        .errorAlert($actionError)
        .confirmationDialog("Remove your photo?", isPresented: $confirmRemovePhoto, titleVisibility: .visible) {
            Button("Remove Photo", role: .destructive) { Task { await removeAvatar() } }
        }
        .sheet(isPresented: $isCropPresented, onDismiss: { photoToCrop = nil }) {
            if let photoToCrop {
                AvatarCropView(image: photoToCrop) { croppedImage in
                    Task { await uploadCroppedPhoto(croppedImage) }
                }
            }
        }
        .onChange(of: photoPickerItem) { _, item in
            guard let item else { return }
            Task { await uploadSelectedPhoto(item) }
        }
    }

    private var photoSection: some View {
        Section {
            AccountSummary(user: user, isUploading: isUploadingAvatar, apiClient: apiClient)
                .id(avatarRefreshID)

            PhotosPicker(selection: $photoPickerItem, matching: .images) {
                FeatureEntryLabel(title: "Change Photo", subtitle: "Choose a profile photo", systemImage: "person.crop.square")
            }
            .disabled(isUploadingAvatar)
            .accessibilityIdentifier("Change Photo")

            if user?.avatarURL.hasPrefix("/avatar/") == true {
                Button(role: .destructive) {
                    confirmRemovePhoto = true
                } label: {
                    Label("Remove Photo", systemImage: "trash")
                }
                .disabled(isUploadingAvatar)
            }
        }
        .listRowBackground(AppTheme.surface)
    }

    private func signOut() async {
        do {
            try await ChoreNotificationManager.shared.disconnect()
            authManager.signOut()
            onSignOut()
        } catch { actionError = .from(error) }
    }

    private func uploadSelectedPhoto(_ item: PhotosPickerItem) async {
        defer { photoPickerItem = nil }
        do {
            guard let rawData = try await item.loadTransferable(type: Data.self) else { return }
            guard let image = UIImage(data: rawData) else {
                actionError = .from(ProfilePhotoError.invalidImage)
                return
            }
            photoToCrop = image
            isCropPresented = true
        } catch {
            actionError = .from(error)
        }
    }

    private func uploadCroppedPhoto(_ image: UIImage) async {
        isUploadingAvatar = true
        defer { isUploadingAvatar = false }
        do {
            guard let uploadData = AvatarPhotoProcessor.jpegData(for: image) else {
                throw ProfilePhotoError.encodingFailed
            }
            let mimeType = "image/jpeg"
            let updated = try await apiClient.uploadAvatar(imageData: uploadData, mimeType: mimeType)
            user = updated
            avatarRefreshID = UUID()
        } catch {
            actionError = .from(error)
        }
    }

    private func removeAvatar() async {
        isUploadingAvatar = true
        defer { isUploadingAvatar = false }
        do {
            try await apiClient.deleteAvatar()
            user = try await apiClient.fetchMe()
            avatarRefreshID = UUID()
        } catch {
            actionError = .from(error)
        }
    }
}

/// The person's photo, name, email and family role.
struct AccountSummary: View {
    let user: User?
    var isUploading = false
    let apiClient: any APIClientProtocol
    @Environment(AuthManager.self) private var authManager

    private var displayName: String { user?.name ?? authManager.displayName }
    private var displayEmail: String { user?.email ?? authManager.email }
    private var isAdmin: Bool { user?.isAdmin ?? false }

    var body: some View {
        HStack(spacing: 14) {
            UserAvatar(user: user, size: 56, apiClient: apiClient)
                .overlay {
                    if isUploading {
                        ProgressView()
                            .scaleEffect(0.8)
                            .padding(6)
                            .background(AppTheme.surface, in: Circle())
                    }
                }
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 4) {
                Text(displayName)
                    .font(.body.weight(.semibold))
                if !displayEmail.isEmpty {
                    Text(displayEmail)
                        .font(.subheadline)
                        .foregroundStyle(AppTheme.secondary)
                }
                Label(isAdmin ? "Family admin" : "Family member", systemImage: isAdmin ? "person.2.fill" : "person.fill")
                    .font(.caption)
                    .foregroundStyle(AppTheme.secondary)
                    .padding(.top, 2)
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 6)
    }
}
